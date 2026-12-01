package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/app/command"
	"minibox/services/catalog/internal/integrations/storage"
)

const fileManager = app.PermissionFileManage

// startSeaweed chạy SeaweedFS (S3 ở cổng 8333) với cấu hình identity s3Config (rỗng = không bật xác thực), tạo bucket
// catalog-files bằng credential accessKey/secretKey và trả địa chỉ S3.
func startSeaweed(t *testing.T, s3Config, accessKey, secretKey string) string {
	t.Helper()
	ctx := context.Background()
	options := []testcontainers.ContainerCustomizer{
		testcontainers.WithExposedPorts("8333/tcp"),
		testcontainers.WithCmd("server", "-dir=/data", "-s3", "-s3.port=8333"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/healthz").WithPort("8333/tcp").WithStartupTimeout(2 * time.Minute)),
	}
	if s3Config != "" {
		options = append(options,
			testcontainers.WithFiles(testcontainers.ContainerFile{Reader: strings.NewReader(s3Config), ContainerFilePath: "/etc/minibox/s3.json", FileMode: 0o644}),
			testcontainers.WithCmd("server", "-dir=/data", "-s3", "-s3.port=8333", "-s3.config=/etc/minibox/s3.json"))
	}
	container, err := testcontainers.Run(ctx, "chrislusf/seaweedfs:4.55", options...)
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := container.PortEndpoint(ctx, "8333/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	client, err := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4(accessKey, secretKey, ""), Region: "us-east-1",
		BucketLookup: minio.BucketLookupPath})
	if err != nil {
		t.Fatal(err)
	}
	// Cổng S3 mở (healthz) trước khi filer nhận ghi; SeaweedFS không có tín hiệu sẵn sàng nào khác nên thử tạo bucket tới 60 giây.
	deadline := time.Now().Add(time.Minute)
	for err = client.MakeBucket(ctx, command.BucketFiles, minio.MakeBucketOptions{}); err != nil; err = client.MakeBucket(ctx, command.BucketFiles, minio.MakeBucketOptions{}) {
		if time.Now().After(deadline) {
			t.Fatalf("tạo bucket: %v", err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return "http://" + endpoint
}

// stl dựng STL nhị phân hợp lệ 2 tam giác với header 80 byte bắt đầu bằng header.
func stl(header string) []byte {
	content := make([]byte, 84+50*2)
	copy(content, header)
	binary.LittleEndian.PutUint32(content[80:], 2)
	return content
}

type uploadTicket struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	ContentType string `json:"contentType"`
}

type uploadView struct {
	ID           string  `json:"id"`
	Status       string  `json:"status"`
	RejectReason *string `json:"rejectReason"`
	Sha256       *string `json:"sha256"`
}

// requestTicket xin presigned PUT cho file in content, yêu cầu 200.
func (client apiClient) requestTicket(content []byte, fileName string) uploadTicket {
	client.t.Helper()
	status, body := client.send(http.MethodPost, "/admin/uploads", fileManager, map[string]any{"fileName": fileName, "contentType": "model/stl", "size": len(content)})
	var ticket uploadTicket
	if status != http.StatusOK || json.Unmarshal(body, &ticket) != nil {
		client.t.Fatalf("xin URL: %d %s", status, body)
	}
	return ticket
}

// rawStatus gửi request trần (không chữ ký) tới kho, trả status.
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

// inspectAll chạy bước kiểm nền tới khi hết upload chờ kiểm (thay worker để test xác định).
func inspectAll(t *testing.T, uploads *command.Uploads) {
	t.Helper()
	for {
		id, err := uploads.InspectNext(context.Background(), nil)
		if err != nil {
			t.Fatalf("kiểm upload %s: %v", id, err)
		}
		if id == "" {
			return
		}
	}
}

// putAndComplete PUT content theo vé, báo xong, chạy bước kiểm và trả trạng thái cuối.
func (client apiClient) putAndComplete(uploads *command.Uploads, ticket uploadTicket, content []byte) uploadView {
	client.t.Helper()
	if status := rawStatus(client.t, http.MethodPut, ticket.URL, ticket.ContentType, content); status != http.StatusOK {
		client.t.Fatalf("PUT presigned: %d", status)
	}
	var state uploadView
	client.get("/admin/uploads/"+ticket.ID, fileManager, &state)
	if state.Status != "pending" {
		client.t.Fatalf("trước khi báo xong: %s", state.Status)
	}
	if status := client.status(http.MethodPost, "/admin/uploads/"+ticket.ID+"/complete", fileManager, nil); status != http.StatusNoContent {
		client.t.Fatalf("báo xong: %d", status)
	}
	inspectAll(client.t, uploads)
	client.get("/admin/uploads/"+ticket.ID, fileManager, &state)
	return state
}

func TestUploadQuaQuarantine(t *testing.T) {
	s3 := startSeaweed(t, "", "test", "test")
	objects, err := storage.New(storage.Config{ServiceURL: s3, AccessKey: "test", SecretKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	server, migratorConnectionString, uploads := startCatalogWithStorage(t, objects)
	client := apiClient{t: t, server: server, migrator: migratorConnectionString}

	t.Run("ac242_1 upload file in qua presigned PUT vào quarantine/, kiểm định dạng + quét (ClamAV giả); chưa đạt thì không có ở key dùng được", func(t *testing.T) {
		client := client
		client.t = t
		head := func(key string) int {
			return rawStatus(t, http.MethodHead, s3+"/"+command.BucketFiles+"/"+key, "", nil)
		}

		clean := stl("minibox lamp")
		ticket := client.requestTicket(clean, "den.stl")
		if !strings.Contains(ticket.URL, "/"+command.BucketFiles+"/quarantine/"+ticket.ID+"?") {
			t.Fatalf("URL không trỏ quarantine/: %s", ticket.URL)
		}
		ready := client.putAndComplete(uploads, ticket, clean)
		digest := sha256.Sum256(clean)
		if ready.Status != "ready" || ready.Sha256 == nil || *ready.Sha256 != hex.EncodeToString(digest[:]) {
			t.Fatalf("upload sạch: %+v", ready)
		}
		if head("files/"+ready.ID) != http.StatusOK || head("quarantine/"+ready.ID) != http.StatusNotFound {
			t.Fatal("file sạch chưa chuyển sang files/")
		}

		infectedContent := stl(`X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*`)
		infected := client.putAndComplete(uploads, client.requestTicket(infectedContent, "virus.stl"), infectedContent)
		fakeContent := []byte("MZ this is an exe")
		fake := client.putAndComplete(uploads, client.requestTicket(fakeContent, "fake.stl"), fakeContent)
		for _, check := range []struct {
			upload uploadView
			reason string
		}{{infected, "infected"}, {fake, "format_mismatch"}} {
			if check.upload.Status != "rejected" || check.upload.RejectReason == nil || *check.upload.RejectReason != check.reason || check.upload.Sha256 != nil {
				t.Errorf("upload %s: %+v", check.reason, check.upload)
			}
			if head("files/"+check.upload.ID) != http.StatusNotFound || head("quarantine/"+check.upload.ID) != http.StatusNotFound {
				t.Errorf("upload %s còn trong kho", check.reason)
			}
		}
		if status := client.status(http.MethodPost, "/admin/uploads/"+fake.ID+"/complete", fileManager, nil); status != http.StatusConflict {
			t.Fatalf("báo xong lại sau khi kiểm: %d", status)
		}

		// Loại không phải file in hoặc quá 100 MiB bị từ chối ngay khi xin URL; thiếu quyền 403.
		for _, body := range []map[string]any{
			{"fileName": "a.exe", "contentType": "application/x-msdownload", "size": 10},
			{"fileName": "a.stl", "contentType": "model/stl", "size": 104857601},
		} {
			if status := client.status(http.MethodPost, "/admin/uploads", fileManager, body); status != http.StatusBadRequest {
				t.Errorf("xin URL %v: %d", body, status)
			}
		}
		if status := client.status(http.MethodPost, "/admin/uploads", editor, map[string]any{"fileName": "a.stl", "contentType": "model/stl", "size": 10}); status != http.StatusForbidden {
			t.Fatalf("thiếu quyền: %d", status)
		}
		if got := client.count("SELECT count(*) FROM audit_log WHERE action = 'FileUploadCompleted'"); got != 3 {
			t.Fatalf("audit FileUploadCompleted: %d", got)
		}
		if got := client.count("SELECT count(*) FROM audit_log WHERE action IN ('FileUploadAccepted', 'FileUploadRejected') AND actor = 'system'"); got != 3 {
			t.Fatalf("audit kết quả kiểm do system ghi: %d", got)
		}
	})

	t.Run("báo xong khi chưa PUT thì bị từ chối missing; xin URL lặp cùng Idempotency-Key trả lại vé lần đầu", func(t *testing.T) {
		client := client
		client.t = t
		ticket := client.requestTicket(stl("x"), "x.stl")
		if status := client.status(http.MethodPost, "/admin/uploads/"+ticket.ID+"/complete", fileManager, nil); status != http.StatusNoContent {
			t.Fatalf("báo xong: %d", status)
		}
		inspectAll(t, uploads)
		var state uploadView
		client.get("/admin/uploads/"+ticket.ID, fileManager, &state)
		if state.Status != "rejected" || *state.RejectReason != "missing" {
			t.Fatalf("chưa PUT: %+v", state)
		}
		key := uuid.NewString()
		body := map[string]any{"fileName": "y.stl", "contentType": "model/stl", "size": 10}
		_, first := client.send(http.MethodPost, "/admin/uploads", fileManager, body, key)
		_, second := client.send(http.MethodPost, "/admin/uploads", fileManager, body, key)
		if !bytes.Equal(first, second) {
			t.Fatalf("vé khác nhau: %s / %s", first, second)
		}
	})
}

func TestKhoFileInKhongCongKhai(t *testing.T) {
	t.Run("ac242_4 bucket catalog-files bật xác thực: không có presigned URL/credential thì không đọc, ghi, liệt kê được; presigned PUT của catalog vẫn dùng được", func(t *testing.T) {
		// Cấu hình như môi trường thật (seaweedfs_s3.json): identity catalog chỉ có quyền trên bucket catalog-*, không có quyền ẩn danh.
		const s3Config = `{"identities":[{"name":"catalog","credentials":[{"accessKey":"catalog-key","secretKey":"catalog-secret"}],
  "actions":["Admin:catalog-files","Read:catalog-files","Write:catalog-files","List:catalog-files"]}]}`
		s3 := startSeaweed(t, s3Config, "catalog-key", "catalog-secret")
		objects, err := storage.New(storage.Config{ServiceURL: s3, AccessKey: "catalog-key", SecretKey: "catalog-secret"})
		if err != nil {
			t.Fatal(err)
		}
		server, migratorConnectionString, uploads := startCatalogWithStorage(t, objects)
		client := apiClient{t: t, server: server, migrator: migratorConnectionString}

		content := stl("private print file")
		ticket := client.requestTicket(content, "den.stl")
		if state := client.putAndComplete(uploads, ticket, content); state.Status != "ready" { // presigned PUT hợp lệ với bucket bật xác thực
			t.Fatalf("upload: %+v", state)
		}
		key := s3 + "/" + command.BucketFiles + "/files/" + ticket.ID
		for name, status := range map[string]int{
			"đọc trần":            rawStatus(t, http.MethodGet, key, "", nil),
			"liệt kê trần":        rawStatus(t, http.MethodGet, s3+"/"+command.BucketFiles+"?list-type=2", "", nil),
			"ghi đè trần":         rawStatus(t, http.MethodPut, key, "", []byte("x")),
			"URL ký cho key khác": rawStatus(t, http.MethodGet, strings.Replace(ticket.URL, "/quarantine/", "/files/", 1), "", nil),
		} {
			if status != http.StatusForbidden {
				t.Errorf("%s: %d", name, status)
			}
		}
	})
}

type fileVersionBody struct {
	Number   int32  `json:"number"`
	UploadID string `json:"uploadId"`
	Sha256   string `json:"sha256"`
}

type digitalFileBody struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Version  int64             `json:"version"`
	Versions []fileVersionBody `json:"versions"`
	Source   *struct {
		Kind                   string  `json:"kind"`
		Attribution            *string `json:"attribution"`
		EvidenceUploadID       *string `json:"evidenceUploadId"`
		GrantBuyerPrintForSale bool    `json:"grantBuyerPrintForSale"`
	} `json:"source"`
	License *struct {
		Kind string `json:"kind"`
	} `json:"license"`
}

// readyPrintUpload chèn upload file in đã đạt kiểm với SHA-256 lặp ký tự sha.
func (client apiClient) readyPrintUpload(sha byte) string {
	client.t.Helper()
	id := client.upload("print_file", "ready")
	client.exec(fmt.Sprintf("UPDATE file_upload SET sha256 = '%s' WHERE id = '%s'", strings.Repeat(string(sha), 64), id))
	return id
}

// evidenceOf chèn tệp căn cứ đã đạt kiểm do actor tải lên.
func (client apiClient) evidenceOf(actor string) string {
	client.t.Helper()
	id := client.upload("evidence", "ready")
	client.exec(fmt.Sprintf("UPDATE file_upload SET created_by = '%s' WHERE id = '%s'", actor, id))
	return id
}

func (client apiClient) files(product string) []digitalFileBody {
	client.t.Helper()
	var files []digitalFileBody
	client.get("/admin/products/"+product+"/files", fileManager, &files)
	return files
}

func source(kind, evidence string, print, distribute, grant bool, attribution string, shareAlike bool) map[string]any {
	body := map[string]any{"kind": kind, "owner": "Tác giả A", "sourceUrl": "https://example.com/m/1", "license": "CC BY", "scope": "Toàn cầu",
		"printForSale": print, "distributeFile": distribute, "grantBuyerPrintForSale": grant, "shareAlike": shareAlike}
	if evidence != "" {
		body["evidenceUploadId"] = evidence
	}
	if attribution != "" {
		body["attribution"] = attribution
	}
	return body
}

func licensedSource(evidence string) map[string]any {
	return source("licensed", evidence, true, true, false, "", false)
}

func (client apiClient) setRights(product, file string, source, license any) int {
	client.t.Helper()
	version := int64(-1)
	for _, candidate := range client.files(product) {
		if candidate.ID == file {
			version = candidate.Version
		}
	}
	return client.status(http.MethodPut, "/admin/files/"+file+"/rights", fileManager, map[string]any{"source": source, "license": license, "version": version})
}

func (client apiClient) newFile(product string) string {
	client.t.Helper()
	return client.create("/admin/products/"+product+"/files", fileManager, map[string]any{"name": "Mẫu", "uploadId": client.readyPrintUpload('d')})
}

// File số, hồ sơ quyền và media sản phẩm (phần 3, #623) trên DB đã migrate với role thật; port từ ApiHostTests của bản .NET.
func TestFileSoVaMedia(t *testing.T) {
	server, migratorConnectionString := startCatalog(t)
	newClient := func(t *testing.T) apiClient {
		return apiClient{t: t, server: server, migrator: migratorConnectionString}
	}

	t.Run("ac242_2 file số liên kết sản phẩm; mỗi phiên bản có SHA-256, phiên bản mới không ghi đè bản cũ; upload chưa đạt/đã dùng bị từ chối", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("file-1", "")
		first := client.readyPrintUpload('a')
		for _, body := range []map[string]any{
			{"name": "Đèn ngủ", "uploadId": client.upload("print_file", "scanning")},
			{"name": "Đèn ngủ", "uploadId": first, "variantId": uuid.NewString()},
		} {
			if status := client.status(http.MethodPost, "/admin/products/"+product+"/files", fileManager, body); status != http.StatusBadRequest {
				t.Errorf("tạo sai %v: %d", body, status)
			}
		}
		file := client.create("/admin/products/"+product+"/files", fileManager, map[string]any{"name": "Đèn ngủ", "uploadId": first})
		before := client.files(product)[0]
		second := client.readyPrintUpload('b')
		status, body := client.send(http.MethodPost, "/admin/files/"+file+"/versions", fileManager, map[string]any{"uploadId": second, "version": before.Version})
		if status != http.StatusOK || string(body) != "2\n" && string(body) != "2" {
			t.Fatalf("thêm phiên bản: %d %s", status, body)
		}
		for name, request := range map[string]map[string]any{
			"upload đã dùng":       {"uploadId": first, "version": client.files(product)[0].Version},
			"phiên bản bản ghi cũ": {"uploadId": client.readyPrintUpload('c'), "version": before.Version},
		} {
			if status := client.status(http.MethodPost, "/admin/files/"+file+"/versions", fileManager, request); status != http.StatusConflict {
				t.Errorf("%s: %d", name, status)
			}
		}
		after := client.files(product)[0]
		want := []fileVersionBody{{1, first, strings.Repeat("a", 64)}, {2, second, strings.Repeat("b", 64)}}
		if !slices.Equal(after.Versions, want) || after.Versions[0] != before.Versions[0] {
			t.Fatalf("phiên bản: %+v", after.Versions)
		}
		if status := client.status(http.MethodGet, "/admin/products/"+product+"/files", editor, nil); status != http.StatusForbidden {
			t.Fatalf("thiếu quyền: %d", status)
		}
	})

	t.Run("media sản phẩm: ảnh công khai theo thứ tự + alt theo locale lưu và đọc lại; sai version 409; alt thiếu vi 400; cần quyền product.manage", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("media-1", "")
		type mediaBody struct {
			Version int64 `json:"version"`
			Media   []struct {
				MediaID string `json:"mediaId"`
				Alt     []struct {
					Locale string `json:"locale"`
				} `json:"alt"`
			} `json:"media"`
			Previews []any `json:"previews"`
		}
		read := func() mediaBody {
			var media mediaBody
			client.get("/admin/products/"+product+"/media", editor, &media)
			return media
		}
		mediaIDs := func(media mediaBody) []string {
			var ids []string
			for _, item := range media.Media {
				ids = append(ids, item.MediaID)
			}
			return ids
		}
		if empty := read(); empty.Version != 0 || len(empty.Media) != 0 || len(empty.Previews) != 0 {
			t.Fatalf("chưa có media: %+v", empty)
		}
		first, second := uuid.NewString(), uuid.NewString()
		item := func(id string, alt ...map[string]string) map[string]any {
			return map[string]any{"mediaId": id, "alt": alt}
		}
		put := func(version int64, items ...map[string]any) int {
			return client.status(http.MethodPut, "/admin/products/"+product+"/media", editor, map[string]any{"media": items, "version": version})
		}
		if status := put(0, item(first, text("vi", "Đèn"), text("en", "Lamp")), item(second, text("vi", "Góc nghiêng"))); status != http.StatusNoContent {
			t.Fatalf("đặt media: %d", status)
		}
		saved := read()
		if !slices.Equal(mediaIDs(saved), []string{first, second}) || saved.Media[0].Alt[0].Locale != "en" || saved.Media[0].Alt[1].Locale != "vi" {
			t.Fatalf("media: %+v", saved)
		}
		if status := put(saved.Version+5, item(second, text("vi", "x"))); status != http.StatusConflict {
			t.Fatalf("sai version: %d", status)
		}
		if status := put(saved.Version, item(first, text("en", "Lamp"))); status != http.StatusBadRequest {
			t.Fatalf("alt thiếu vi: %d", status)
		}
		if status := put(saved.Version, item(second, text("vi", "Góc nghiêng")), item(first, text("vi", "Đèn"))); status != http.StatusNoContent {
			t.Fatalf("đổi thứ tự: %d", status)
		}
		if ids := mediaIDs(read()); !slices.Equal(ids, []string{second, first}) {
			t.Fatalf("thứ tự: %v", ids)
		}
		if status := client.status(http.MethodGet, "/admin/products/"+uuid.NewString()+"/media", editor, nil); status != http.StatusNotFound {
			t.Fatalf("sản phẩm không có: %d", status)
		}
		if status := client.status(http.MethodGet, "/admin/products/"+product+"/media", fileManager, nil); status != http.StatusForbidden {
			t.Fatalf("thiếu quyền: %d", status)
		}
	})

	t.Run("ac243_3 asset xem trước ở catalog-preview là preview/{sha256}.glb; key/đường dẫn file in bị 400; DB chặn dòng product_preview có sha256 sai dạng", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("media-2", "")
		printUpload := client.readyPrintUpload('c')
		hash := strings.Repeat("d", 64)
		put := func(sha string) int {
			return client.status(http.MethodPut, "/admin/products/"+product+"/previews", editor, map[string]any{"previews": []any{map[string]any{"sha256": sha}}, "version": 0})
		}
		for _, bad := range []string{"files/" + printUpload, printUpload, strings.ToUpper(strings.Repeat("c", 64))} {
			if status := put(bad); status != http.StatusBadRequest {
				t.Errorf("%s: %d", bad, status)
			}
		}
		if status := put(hash); status != http.StatusNoContent {
			t.Fatalf("đặt preview: %d", status)
		}
		var media struct {
			Previews []struct {
				Bucket string `json:"bucket"`
				Key    string `json:"key"`
				Sha256 string `json:"sha256"`
			} `json:"previews"`
		}
		client.get("/admin/products/"+product+"/media", editor, &media)
		if len(media.Previews) != 1 || media.Previews[0].Bucket != "catalog-preview" || media.Previews[0].Key != "preview/"+hash+".glb" || media.Previews[0].Sha256 != hash {
			t.Fatalf("preview: %+v", media.Previews)
		}
		if got := client.count(fmt.Sprintf("SELECT count(*) FROM product_preview WHERE sha256 = '%s'", strings.Repeat("c", 64))); got != 0 {
			t.Fatalf("ghi lọt: %d", got)
		}
		if _, err := pgtestExec(client, fmt.Sprintf("INSERT INTO product_preview (id, product_id, sha256, position) VALUES ('%s', '%s', 'files/%s', 0)",
			uuid.NewString(), product, printUpload)); err == nil {
			t.Fatal("DB nhận sha256 sai dạng")
		}
	})

	t.Run("ac242_3 sản phẩm dùng file nguồn bên thứ ba không gửi duyệt được khi thiếu hồ sơ, bằng chứng giấy phép hoặc quyền in để bán", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("rights-1", "")
		client.ready(product, "RIGHTS-1")
		file := client.newFile(product)
		if status := client.submit(product, submitter); status != http.StatusConflict {
			t.Fatalf("chưa khai nguồn: %d", status)
		}
		if status := client.setRights(product, file, licensedSource(""), nil); status != http.StatusNoContent {
			t.Fatalf("khai nguồn: %d", status)
		}
		if status := client.submit(product, submitter); status != http.StatusConflict {
			t.Fatalf("thiếu bằng chứng: %d", status)
		}
		evidence := client.evidenceOf("staff-1")
		if status := client.setRights(product, file, licensedSource(client.upload("evidence", "scanning")), nil); status != http.StatusBadRequest {
			t.Fatalf("bằng chứng chưa đạt: %d", status)
		}
		if status := client.setRights(product, file, source("licensed", evidence, false, true, false, "", false), nil); status != http.StatusNoContent {
			t.Fatalf("thiếu quyền in: %d", status)
		}
		if status := client.submit(product, submitter); status != http.StatusConflict {
			t.Fatalf("thiếu quyền in để bán: %d", status)
		}
		if status := client.setRights(product, file, licensedSource(evidence), nil); status != http.StatusNoContent {
			t.Fatalf("đủ quyền: %d", status)
		}
		if status := client.submit(product, submitter); status != http.StatusNoContent {
			t.Fatalf("gửi duyệt khi đủ: %d", status)
		}
	})

	t.Run("ac242_5 giấy phép bán kèm file rộng hơn nguồn hoặc hẹp hơn trái phép bị từ chối; hợp lệ thì lưu theo file", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("rights-2", "")
		file := client.newFile(product)
		personal := map[string]any{"kind": "personal", "forbidRedistribution": true, "includeAttribution": false}
		commercial := map[string]any{"kind": "commercial", "forbidRedistribution": true, "includeAttribution": true}
		for _, invalid := range []struct {
			source  map[string]any
			license map[string]any
		}{
			{source("licensed", "", true, false, false, "", false), personal},
			{licensedSource(""), commercial},
			{source("licensed", "", true, true, false, "Tác giả A", false), personal},
			{source("licensed", "", true, true, false, "", true), personal},
		} {
			if status := client.setRights(product, file, invalid.source, invalid.license); status != http.StatusBadRequest {
				t.Errorf("%v / %v: %d", invalid.source, invalid.license, status)
			}
		}
		if status := client.setRights(product, file, source("licensed", "", true, true, true, "Tác giả A", false), commercial); status != http.StatusNoContent {
			t.Fatalf("hợp lệ: %d", status)
		}
		saved := client.files(product)[0]
		if saved.License == nil || saved.License.Kind != "commercial" || saved.Source == nil || !saved.Source.GrantBuyerPrintForSale ||
			saved.Source.Attribution == nil || *saved.Source.Attribution != "Tác giả A" {
			t.Fatalf("đã lưu: %+v", saved)
		}
		if status := client.setRights(product, file, map[string]any{"kind": "own", "printForSale": false, "distributeFile": false,
			"grantBuyerPrintForSale": false, "shareAlike": false}, nil); status != http.StatusNoContent {
			t.Fatalf("đổi sang tự thiết kế: %d", status)
		}
		own := client.files(product)[0]
		if own.License != nil {
			t.Fatalf("giấy phép bán chưa gỡ: %+v", own.License)
		}
		if status := client.status(http.MethodPut, "/admin/files/"+file+"/rights", editor, map[string]any{"source": licensedSource(""), "version": own.Version}); status != http.StatusForbidden {
			t.Fatalf("thiếu quyền: %d", status)
		}
	})

	t.Run("595.58 tệp căn cứ do người khác tải lên không gắn mới được (tuyên bố an toàn, nguồn file); tệp đang gắn thì người khác giữ được", func(t *testing.T) {
		client := newClient(t)
		product := client.newProduct("owner-1", "")
		foreign := client.evidenceOf("staff-2")
		if status := client.setSafety(product, []any{}, []any{claim(foreign, "aquatic_safety")}); status != http.StatusBadRequest {
			t.Fatalf("gắn tệp của người khác vào tuyên bố: %d", status)
		}
		if status := client.as("staff-2").setSafety(product, []any{}, []any{claim(foreign, "aquatic_safety")}); status != http.StatusNoContent {
			t.Fatalf("người tải gắn tệp của mình: %d", status)
		}
		if status := client.setSafety(product, []any{text("vi", "Lau khô")}, []any{claim(foreign, "aquatic_safety")}); status != http.StatusNoContent {
			t.Fatalf("giữ tệp đang gắn: %d", status)
		}

		file := client.newFile(product)
		if status := client.setRights(product, file, licensedSource(foreign), nil); status != http.StatusBadRequest {
			t.Fatalf("gắn tệp của người khác vào nguồn file: %d", status)
		}
		if status := client.as("staff-2").setRights(product, file, licensedSource(foreign), nil); status != http.StatusNoContent {
			t.Fatalf("người tải gắn tệp vào nguồn file: %d", status)
		}
		if status := client.setRights(product, file, source("licensed", foreign, true, false, false, "", false), nil); status != http.StatusNoContent {
			t.Fatalf("giữ tệp đang gắn ở nguồn file: %d", status)
		}
	})
}

// pgtestExec chạy sql bằng role migrator, trả lỗi thay vì dừng test (để kiểm ràng buộc DB).
func pgtestExec(client apiClient, sql string) (int64, error) {
	connection, err := pgx.Connect(context.Background(), client.migrator)
	if err != nil {
		client.t.Fatal(err)
	}
	defer connection.Close(context.Background())
	tag, err := connection.Exec(context.Background(), sql)
	return tag.RowsAffected(), err
}
