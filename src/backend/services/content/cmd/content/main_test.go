package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"minibox/internal/pgtest"
	"minibox/pkg/currentuser"
	"minibox/pkg/migrate"
	"minibox/services/content/database"
	"minibox/services/content/internal/app"
	"minibox/services/content/internal/app/command"
	"minibox/services/content/internal/integrations/imaging"
	"minibox/services/content/internal/integrations/malware"
	"minibox/services/content/internal/integrations/storage"
)

var adminConnectionString string

func TestMain(m *testing.M) { pgtest.Main(m, &adminConnectionString) }

// testUserHeader giả lập authn trong test: giá trị là danh sách quyền ở phạm vi "*" (phân tách dấu phẩy) của nhân viên đã MFA.
const testUserHeader = "X-Test-Permissions"

const mediaManager = app.PermissionMediaManage

func fakeAuthenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if permissions := r.Header.Get(testUserHeader); permissions != "" {
			user := currentuser.User{ID: "staff-1", Kind: "staff", AuthenticationMethods: []string{"pwd", "mfa"},
				Permissions: map[string][]string{"*": strings.Split(permissions, ",")}}
			r = r.WithContext(currentuser.With(r.Context(), user))
		}
		next.ServeHTTP(w, r)
	})
}

type apiClient struct {
	t        *testing.T
	server   *httptest.Server
	migrator string
	media    *command.Media
}

// send gửi request JSON với quyền permissions (rỗng = ẩn danh) và Idempotency-Key idempotencyKey (rỗng = không gửi).
func (client apiClient) send(method, path, permissions, idempotencyKey, body string) (int, map[string]any) {
	client.t.Helper()
	request, err := http.NewRequest(method, client.server.URL+path, strings.NewReader(body))
	if err != nil {
		client.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if permissions != "" {
		request.Header.Set(testUserHeader, permissions)
	}
	if idempotencyKey != "" {
		request.Header.Set("Idempotency-Key", idempotencyKey)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		client.t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	var decoded map[string]any
	_ = json.Unmarshal(content, &decoded)
	return response.StatusCode, decoded
}

// startContent migrate DB đã bootstrap role thật rồi chạy API trên role content_app với kho objects, bộ quét và bộ xử lý ảnh giả
// (bộ xử lý libvips thật được test ở integrations/imaging trong image Docker).
func startContent(t *testing.T, objects *storage.Storage) apiClient {
	t.Helper()
	migratorConnectionString, appConnectionString := pgtest.ServiceDB(t, adminConnectionString, serviceName)
	for range 2 { // chạy lại lần hai: migration đã áp bỏ qua
		if err := migrate.Migrate(context.Background(), migratorConnectionString, serviceName, database.Scripts); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := pgxpool.New(context.Background(), appConnectionString)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	media := newMedia(pool, objects, malware.Fake{}, imaging.Fake{})
	handler, err := newAPI(pool, fakeAuthenticate, media)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return apiClient{t: t, server: server, migrator: migratorConnectionString, media: media}
}

// startSeaweed chạy SeaweedFS (S3 ở cổng 8333, không bật xác thực), tạo bucket content-media và trả địa chỉ S3.
func startSeaweed(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	container, err := testcontainers.Run(ctx, "chrislusf/seaweedfs:4.55",
		testcontainers.WithExposedPorts("8333/tcp"),
		testcontainers.WithCmd("server", "-dir=/data", "-s3", "-s3.port=8333"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/healthz").WithPort("8333/tcp").WithStartupTimeout(2*time.Minute)))
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := container.PortEndpoint(ctx, "8333/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	client, err := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4("test", "test", ""), Region: "us-east-1",
		BucketLookup: minio.BucketLookupPath})
	if err != nil {
		t.Fatal(err)
	}
	// Cổng S3 mở (healthz) trước khi filer nhận ghi; SeaweedFS không có tín hiệu sẵn sàng nào khác nên thử tạo bucket tới 60 giây.
	deadline := time.Now().Add(time.Minute)
	for err = client.MakeBucket(ctx, app.MediaBucket, minio.MakeBucketOptions{}); err != nil; err = client.MakeBucket(ctx, app.MediaBucket, minio.MakeBucketOptions{}) {
		if time.Now().After(deadline) {
			t.Fatalf("tạo bucket: %v", err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return "http://" + endpoint
}

// rawStatus gửi request trần tới kho (presigned URL), trả status.
func rawStatus(t *testing.T, method, url, contentType string, content []byte) int {
	t.Helper()
	request, err := http.NewRequest(method, url, bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response.StatusCode
}

// ac243_2 (phần 1): ảnh tải qua presigned PUT vào quarantine/ của content-media, báo xong chuyển sang processing; xử lý nền ở
// Test_ac243_2_xu_ly_nen_thanh_cac_ban_cong_khai.
func Test_ac243_2_anh_tai_qua_presigned_put_vao_quarantine(t *testing.T) {
	s3 := startSeaweed(t)
	objects, err := storage.New(storage.Config{ServiceURL: s3, AccessKey: "test", SecretKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	client := startContent(t, objects)
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...)

	request := `{"fileName":"anh.png","contentType":"image/png","size":108}`
	status, ticket := client.send(http.MethodPost, "/admin/media", mediaManager, "media-key-0000001", request)
	if status != http.StatusOK || ticket["contentType"] != "image/png" {
		t.Fatalf("xin URL: %d %v", status, ticket)
	}
	id, _ := ticket["id"].(string)
	url, _ := ticket["url"].(string)
	if !strings.HasPrefix(url, s3+"/"+app.MediaBucket+"/quarantine/"+id+"?") {
		t.Fatalf("URL phải trỏ quarantine/<id> của %s: %s", app.MediaBucket, url)
	}
	if _, replayed := client.send(http.MethodPost, "/admin/media", mediaManager, "media-key-0000001", request); replayed["id"] != id {
		t.Fatalf("lặp Idempotency-Key phải trả vé cũ: %v", replayed)
	}
	if status := rawStatus(t, http.MethodPut, url, "image/png", png); status != http.StatusOK {
		t.Fatalf("PUT presigned: %d", status)
	}
	for range 2 { // báo lặp khi đang xử lý vẫn 204, không ghi audit lần hai
		if status, problem := client.send(http.MethodPost, "/admin/media/"+id+"/complete", mediaManager, "", ""); status != http.StatusNoContent {
			t.Fatalf("báo xong: %d %v", status, problem)
		}
	}
	status, image := client.send(http.MethodGet, "/admin/media/"+id, mediaManager, "", "")
	if status != http.StatusOK || image["status"] != "processing" || image["fileName"] != "anh.png" || image["width"] != nil ||
		image["rejectReason"] != nil || len(image["renditions"].([]any)) != 0 {
		t.Fatalf("xem ảnh: %d %v", status, image)
	}
	state := pgtest.Scalar[string](t, client.migrator, `SELECT
		(SELECT string_agg(action || ':' || actor || ':' || aggregate_id, ',') FROM audit_log) || ' | ' ||
		(SELECT kind || ':' || declared_size || ':' || created_by || ':v' || version FROM media_image)`)
	if state != "MediaUploadCompleted:staff-1:"+id+" | png:108:staff-1:v1" {
		t.Fatalf("audit | ảnh = %q", state)
	}

	// Ảnh đã có kết quả thì không báo xong lại được.
	if _, err := pgtestExec(client.migrator, "UPDATE media_image SET status = 'ready' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	const missing = "/admin/media/0197a8c4-0000-7000-8000-000000000000"
	type rejection struct {
		name, method, path, permissions, key, body, code string
		status                                           int
	}
	for _, testCase := range []rejection{
		{"ảnh đã xử lý", http.MethodPost, "/admin/media/" + id + "/complete", mediaManager, "", "", "Media.AlreadyProcessed", http.StatusConflict},
		{"svg không nhận", http.MethodPost, "/admin/media", mediaManager, "media-key-0000002", `{"fileName":"a.svg","contentType":"image/svg+xml","size":10}`, "Media.TypeNotAllowed", http.StatusBadRequest},
		{"quá 20 MiB", http.MethodPost, "/admin/media", mediaManager, "media-key-0000003", `{"fileName":"a.png","contentType":"image/png","size":20971521}`, "Media.SizeInvalid", http.StatusBadRequest},
		{"tên chứa /", http.MethodPost, "/admin/media", mediaManager, "media-key-0000004", `{"fileName":"../a.png","contentType":"image/png","size":10}`, "Media.FileNameInvalid", http.StatusBadRequest},
		{"thiếu Idempotency-Key", http.MethodPost, "/admin/media", mediaManager, "", `{"fileName":"a.png","contentType":"image/png","size":10}`, "", http.StatusBadRequest},
		{"thiếu quyền", http.MethodPost, "/admin/media", "content.post.manage", "media-key-0000005", `{"fileName":"a.png","contentType":"image/png","size":10}`, "auth.forbidden", http.StatusForbidden},
		{"ẩn danh", http.MethodGet, "/admin/media/" + id, "", "", "", "auth.unauthenticated", http.StatusUnauthorized},
		{"không có ảnh khi xem", http.MethodGet, missing, mediaManager, "", "", "Media.NotFound", http.StatusNotFound},
		{"không có ảnh khi báo xong", http.MethodPost, missing + "/complete", mediaManager, "", "", "Media.NotFound", http.StatusNotFound},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			status, problem := client.send(testCase.method, testCase.path, testCase.permissions, testCase.key, testCase.body)
			if status != testCase.status || testCase.code != "" && problem["code"] != testCase.code {
				t.Fatalf("muốn %d %s, có %d %v", testCase.status, testCase.code, status, problem)
			}
		})
	}
	if count := pgtest.Scalar[int64](t, client.migrator, "SELECT count(*) FROM media_image"); count != 1 {
		t.Fatalf("lệnh bị từ chối không được tạo ảnh: %d", count)
	}
}

// pgtestExec chạy câu lệnh ghi bằng role migrator (dựng trạng thái mà phần 2 mới ghi được qua API).
func pgtestExec(connectionString, sql string, arguments ...any) (int64, error) {
	pool, err := pgxpool.New(context.Background(), connectionString)
	if err != nil {
		return 0, err
	}
	defer pool.Close()
	tag, err := pool.Exec(context.Background(), sql, arguments...)
	return tag.RowsAffected(), err
}

func Test_ac250_2_anh_cong_khai_theo_ids_chi_tra_anh_ready(t *testing.T) {
	client := startContent(t, nil)
	const ready, pending, missing = "0197a8c4-0000-7000-8000-000000000001", "0197a8c4-0000-7000-8000-000000000002", "0197a8c4-0000-7000-8000-000000000003"
	sha := strings.Repeat("a", 64)
	if _, err := pgtestExec(client.migrator, `INSERT INTO media_image (id, file_name, kind, declared_size, status, width, height, created_by, created_at, updated_at)
		VALUES ($1, 'a.png', 'png', 10, 'ready', 1200, 900, 'staff-1', now(), now()), ($2, 'b.png', 'png', 10, 'processing', NULL, NULL, 'staff-1', now(), now());
		`, ready, pending); err != nil {
		t.Fatal(err)
	}
	if _, err := pgtestExec(client.migrator, `INSERT INTO media_rendition (media_id, key, width, height, format, size) VALUES
		($1, 'public/'||$2||'.webp', 1200, 900, 'webp', 300), ($1, 'public/'||$3||'.webp', 480, 360, 'webp', 100)`,
		ready, sha, strings.Repeat("b", 64)); err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequest(http.MethodGet, client.server.URL+"/media?ids="+ready+"&ids="+pending+"&ids="+missing, nil)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var images []struct {
		ID         string `json:"id"`
		Width      int32  `json:"width"`
		Height     int32  `json:"height"`
		Renditions []struct {
			Width int32  `json:"width"`
			Path  string `json:"path"`
		} `json:"renditions"`
	}
	if err := json.NewDecoder(response.Body).Decode(&images); err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("%d %v", response.StatusCode, err)
	}
	if fmt.Sprint(images) != fmt.Sprintf("[{%s 1200 900 [{480 /media/%s.webp} {1200 /media/%s.webp}]}]", ready, strings.Repeat("b", 64), sha) {
		t.Fatalf("ảnh công khai (ẩn danh, chỉ ready): %v", images)
	}
	if status, _ := client.send(http.MethodGet, "/media", "", "", ""); status != http.StatusBadRequest {
		t.Fatalf("thiếu ids: %d", status)
	}
}
