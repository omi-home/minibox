package migrate

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"minibox/internal/pgtest"
)

// PostgreSQL 18 tạm dùng chung cho cả gói; mỗi test một database sạch có role demo_migrator và schema demo như sau bootstrap (spec §4.2–4.4).
var adminConnectionString string

func TestMain(m *testing.M) { pgtest.Main(m, &adminConnectionString) }

var scripts = os.DirFS("testdata")

// freshDB tạo database riêng, trả chuỗi kết nối bằng role demo_migrator (chủ schema demo).
// Mật khẩu "pw" chỉ dùng cho container Testcontainers tạm, không sao chép sang cấu hình thật.
func freshDB(t *testing.T) string {
	t.Helper()
	pgtest.Exec(t, adminConnectionString, `DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'demo_migrator') THEN
	  CREATE ROLE demo_migrator LOGIN PASSWORD 'pw'; END IF; END $$;
	ALTER ROLE demo_migrator SET search_path = demo;`)
	database := pgtest.DB(t, adminConnectionString, "REVOKE ALL ON SCHEMA public FROM PUBLIC; CREATE SCHEMA demo AUTHORIZATION demo_migrator;")
	parsedURL, _ := url.Parse(database)
	return withDB(t, adminConnectionString, strings.TrimPrefix(parsedURL.Path, "/"), "demo_migrator")
}

// withDB đổi database (và user nếu có) trong chuỗi kết nối admin.
func withDB(t *testing.T, connectionString, database, user string) string {
	t.Helper()
	parsedURL, err := url.Parse(connectionString)
	if err != nil {
		t.Fatal(err)
	}
	parsedURL.Path = "/" + database
	if user != "" {
		parsedURL.User = url.UserPassword(user, "pw")
	}
	return parsedURL.String()
}

// filterFS chỉ để lộ script mà keep chấp nhận (giả lập bản phát hành cũ).
type filterFS struct {
	fs.FS
	keep func(string) bool
}

func (filtered filterFS) Glob(pattern string) ([]string, error) {
	matches, err := fs.Glob(filtered.FS, pattern)
	var kept []string
	for _, path := range matches {
		if filtered.keep(path) {
			kept = append(kept, path)
		}
	}
	return kept, err
}

const journal = "SELECT string_agg(scriptname, ',' ORDER BY schemaversionsid) FROM demo.schema_versions"

func Test_ac180_3_migrate_db_sach_len_phien_ban_moi_nhat(t *testing.T) {
	connectionString := freshDB(t)
	if err := Migrate(context.Background(), connectionString, "demo", scripts); err != nil {
		t.Fatal(err)
	}
	if count := pgtest.Scalar[int64](t, connectionString, "SELECT count(*) FROM demo.schema_versions"); count != 2 {
		t.Fatalf("journal = %d dòng, muốn 2", count)
	}
	if count := pgtest.Scalar[int64](t, connectionString, "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'demo' AND table_name = 'item' AND column_name = 'note'"); count != 1 {
		t.Fatal("thiếu cột note của migration 0002")
	}
	if count := pgtest.Scalar[int64](t, connectionString, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'"); count != 0 {
		t.Fatal("không được tạo bảng ở public")
	}
}

func Test_ac180_4_nang_cap_giu_du_lieu_chay_lai_khong_doi(t *testing.T) {
	connectionString := freshDB(t)
	only0001 := filterFS{scripts, func(path string) bool {
		return !strings.HasPrefix(path, "scripts/migrations/") || strings.Contains(path, "0001_")
	}}
	if err := Migrate(context.Background(), connectionString, "demo", only0001); err != nil {
		t.Fatal(err)
	}
	pgtest.Exec(t, connectionString, "INSERT INTO item (name) VALUES ('rau cải')")

	if err := Migrate(context.Background(), connectionString, "demo", scripts); err != nil {
		t.Fatal(err)
	}
	if value := pgtest.Scalar[string](t, connectionString, "SELECT name FROM item"); value != "rau cải" {
		t.Fatalf("mất dữ liệu: %q", value)
	}
	before := pgtest.Scalar[string](t, connectionString, "SELECT string_agg(scriptname || applied::text, ',' ORDER BY schemaversionsid) FROM demo.schema_versions")
	if err := Migrate(context.Background(), connectionString, "demo", scripts); err != nil {
		t.Fatal(err)
	}
	if after := pgtest.Scalar[string](t, connectionString, "SELECT string_agg(scriptname || applied::text, ',' ORDER BY schemaversionsid) FROM demo.schema_versions"); after != before {
		t.Fatalf("chạy lại đổi journal: %q → %q", before, after)
	}
}

// Journal do DbUp (.NET) tạo trước đây: Go đọc đúng cột và không chạy lại script đã ghi (finding 595.2).
func TestJournalDbUpHienCoKhongChayLaiScriptCu(t *testing.T) {
	connectionString := freshDB(t)
	pgtest.Exec(t, connectionString, `CREATE TABLE demo.schema_versions (
	  schemaversionsid serial NOT NULL,
	  scriptname character varying(255) NOT NULL,
	  applied timestamp without time zone NOT NULL,
	  CONSTRAINT "PK_schema_versions_Id" PRIMARY KEY (schemaversionsid));
	CREATE TABLE item (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, name text NOT NULL);
	INSERT INTO demo.schema_versions (scriptname, applied) VALUES ('scripts/migrations/0001_create_item.sql', now());`)

	if err := Migrate(context.Background(), connectionString, "demo", scripts); err != nil {
		t.Fatal(err) // 0001 chạy lại sẽ lỗi vì bảng item đã có
	}
	if value := pgtest.Scalar[string](t, connectionString, journal); value != "scripts/migrations/0001_create_item.sql,scripts/migrations/0002_add_item_note.sql" {
		t.Fatalf("journal = %q", value)
	}
}

func TestScriptLoiTraLoiKhongGhiJournal(t *testing.T) {
	connectionString := freshDB(t)
	pgtest.Exec(t, connectionString, "CREATE TABLE item (id int)") // 0001 sẽ lỗi vì bảng đã có

	err := Migrate(context.Background(), connectionString, "demo", scripts)
	if err == nil || !strings.Contains(err.Error(), "scripts/migrations/0001_create_item.sql") {
		t.Fatalf("muốn lỗi nêu tên script 0001, nhận %v", err)
	}
	if count := pgtest.Scalar[int64](t, connectionString, "SELECT count(*) FROM demo.schema_versions"); count != 0 {
		t.Fatalf("journal ghi %d script dù lỗi", count)
	}
	// Post-Deployment không chạy sau lỗi.
	if value := pgtest.Scalar[string](t, connectionString, "SELECT string_agg(phase, ',' ORDER BY seq) FROM deploy_log"); value != "pre" {
		t.Fatalf("deploy_log = %q", value)
	}
}

func TestPreMigrationsPostPrePostChayMoiLanKhongGhiJournal(t *testing.T) {
	connectionString := freshDB(t)
	for range 2 {
		if err := Migrate(context.Background(), connectionString, "demo", scripts); err != nil {
			t.Fatal(err)
		}
	}
	// Post thấy cột note của 0002 ngay lần đầu → chạy sau Migrations; Pre tạo deploy_log trước mọi script khác.
	if value := pgtest.Scalar[string](t, connectionString, "SELECT string_agg(phase, ',' ORDER BY seq) FROM deploy_log"); value != "pre,post:true,pre,post:true" {
		t.Fatalf("deploy_log = %q", value)
	}
	if value := pgtest.Scalar[string](t, connectionString, journal); value != "scripts/migrations/0001_create_item.sql,scripts/migrations/0002_add_item_note.sql" {
		t.Fatalf("journal = %q", value)
	}
}

func TestRunIfRequested(t *testing.T) {
	connectionString := freshDB(t)
	t.Setenv(ConnectionStringEnv, "")
	if _, ok := RunIfRequested(nil, "demo", scripts); ok {
		t.Fatal("không có cờ thì không migrate")
	}
	if code, ok := RunIfRequested([]string{Flag}, "demo", scripts); !ok || code != 1 {
		t.Fatalf("thiếu %s phải exit 1, nhận %d %v", ConnectionStringEnv, code, ok)
	}
	t.Setenv(ConnectionStringEnv, connectionString)
	if code, ok := RunIfRequested([]string{Flag}, "demo", scripts); !ok || code != 0 {
		t.Fatalf("muốn exit 0, nhận %d %v", code, ok)
	}
	if count := pgtest.Scalar[int64](t, connectionString, "SELECT count(*) FROM demo.schema_versions"); count != 2 {
		t.Fatalf("journal = %d dòng", count)
	}
}

func TestSchemaKhongHopLeBiTuChoi(t *testing.T) {
	if err := Migrate(context.Background(), "postgres://x", `demo"; DROP`, scripts); err == nil {
		t.Fatal("schema lạ phải bị từ chối trước khi kết nối")
	}
}

// Script thật của mọi service (services/<svc>/database/) chạy được bằng migrator Go sau bootstrap thật,
// rồi chạy lại không đổi journal — bắt khác biệt với DbUp (dollar-quote, DO block, nhiều câu lệnh).
func TestScriptThatCuaMoiServiceChayDuoc(t *testing.T) {
	servicesDirectory := filepath.Join("..", "..", "services")
	entries, err := os.ReadDir(servicesDirectory)
	if err != nil {
		t.Fatal(err)
	}
	var services []string
	passwords := map[string]string{}
	for _, entry := range entries {
		if _, err := os.Stat(filepath.Join(servicesDirectory, entry.Name(), "database", "scripts", "migrations")); err == nil {
			services = append(services, entry.Name())
			passwords[entry.Name()+"_migrator"], passwords[entry.Name()+"_app"] = "pw", "pw"
		}
	}
	bootstrapSQL, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "database", "bootstrap", "bootstrap.sql"))
	if err != nil {
		t.Fatal(err)
	}
	passwordsJSON, _ := json.Marshal(passwords)
	connection, err := pgx.Connect(context.Background(), adminConnectionString)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(context.Background())
	for _, setting := range [][2]string{{"minibox.services", strings.Join(services, ",")}, {"minibox.passwords", string(passwordsJSON)}, {"minibox.new_passwords", ""}} {
		if _, err := connection.Exec(context.Background(), "SELECT set_config($1, $2, false)", setting[0], setting[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := connection.Exec(context.Background(), strings.Replace(string(bootstrapSQL), `\set ON_ERROR_STOP on`, "", 1)); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	for _, service := range services {
		t.Run(service, func(t *testing.T) {
			connectionString := withDB(t, adminConnectionString, "minibox", service+"_migrator")
			serviceScripts := os.DirFS(filepath.Join(servicesDirectory, service, "database"))
			if err := Migrate(context.Background(), connectionString, service, serviceScripts); err != nil {
				t.Fatal(err)
			}
			journalQuery := "SELECT count(*) || ':' || string_agg(scriptname, ',' ORDER BY schemaversionsid) FROM " + pgx.Identifier{service, "schema_versions"}.Sanitize()
			before := pgtest.Scalar[string](t, connectionString, journalQuery)
			if err := Migrate(context.Background(), connectionString, service, serviceScripts); err != nil {
				t.Fatal(err)
			}
			if after := pgtest.Scalar[string](t, connectionString, journalQuery); after != before {
				t.Fatalf("chạy lại đổi journal: %q → %q", before, after)
			}
		})
	}
}

// Hai job --migrate chạy cùng lúc (deploy lặp) không cùng chạy một script: advisory lock theo schema (finding 595.6).
func TestHaiLuotMigrateSongSongKhongChayTrung(t *testing.T) {
	connectionString := freshDB(t)
	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- Migrate(context.Background(), connectionString, "demo", scripts) }()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if value := pgtest.Scalar[string](t, connectionString, journal); value != "scripts/migrations/0001_create_item.sql,scripts/migrations/0002_add_item_note.sql" {
		t.Fatalf("journal = %q", value)
	}
}

// Lỗi kết nối in ra log job migrate không chứa mật khẩu trong chuỗi kết nối (finding 595.8, giữ khi nâng pgx).
func TestLoiKetNoiKhongLoMatKhau(t *testing.T) {
	err := Migrate(context.Background(), "postgres://demo_migrator:matkhau-bi-mat@127.0.0.1:1/minibox?connect_timeout=2", "demo", scripts)
	if err == nil || strings.Contains(err.Error(), "matkhau-bi-mat") {
		t.Fatalf("lỗi = %v", err)
	}
}
