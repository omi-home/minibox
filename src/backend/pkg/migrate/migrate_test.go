package migrate

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// PostgreSQL 18 tạm dùng chung cho cả gói; mỗi test một database sạch có role demo_migrator và schema demo như sau bootstrap (spec §4.2–4.4).
var admin string

func TestMain(m *testing.M) {
	// Runner windows-latest của GitHub chỉ chạy Windows container; test PostgreSQL chạy ở job Linux và máy dev (Docker Desktop).
	if os.Getenv("CI") != "" && runtime.GOOS == "windows" {
		fmt.Println("bỏ qua pkg/migrate: CI Windows không chạy được container Linux")
		os.Exit(0)
	}
	ctx := context.Background()
	pg, err := postgres.Run(ctx, "postgres:18-alpine", postgres.WithDatabase("minibox"), postgres.BasicWaitStrategies())
	if err != nil {
		panic(err)
	}
	admin, err = pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		panic(err)
	}
	code := m.Run()
	_ = pg.Terminate(ctx)
	os.Exit(code)
}

var scripts = os.DirFS("testdata")

// freshDB tạo database riêng, trả chuỗi kết nối bằng role demo_migrator (chủ schema demo).
// Mật khẩu "pw" chỉ dùng cho container Testcontainers tạm, không sao chép sang cấu hình thật.
func freshDB(t *testing.T) string {
	t.Helper()
	db := "t" + strings.ReplaceAll(uuid.NewString(), "-", "")
	exec(t, admin, `DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'demo_migrator') THEN
	  CREATE ROLE demo_migrator LOGIN PASSWORD 'pw'; END IF; END $$;
	ALTER ROLE demo_migrator SET search_path = demo;`)
	exec(t, admin, "CREATE DATABASE "+db)
	exec(t, withDB(t, admin, db, ""), "REVOKE ALL ON SCHEMA public FROM PUBLIC; CREATE SCHEMA demo AUTHORIZATION demo_migrator;")
	return withDB(t, admin, db, "demo_migrator")
}

// withDB đổi database (và user nếu có) trong chuỗi kết nối admin.
func withDB(t *testing.T, cs, db, user string) string {
	t.Helper()
	u, err := url.Parse(cs)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + db
	if user != "" {
		u.User = url.UserPassword(user, "pw")
	}
	return u.String()
}

// filterFS chỉ để lộ script mà keep chấp nhận (giả lập bản phát hành cũ).
type filterFS struct {
	fs.FS
	keep func(string) bool
}

func (f filterFS) Glob(pattern string) ([]string, error) {
	all, err := fs.Glob(f.FS, pattern)
	var out []string
	for _, p := range all {
		if f.keep(p) {
			out = append(out, p)
		}
	}
	return out, err
}
func exec(t *testing.T, cs, sql string) {
	t.Helper()
	c, err := pgx.Connect(context.Background(), cs)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(context.Background())
	if _, err := c.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func scalar[T any](t *testing.T, cs, sql string) T {
	t.Helper()
	c, err := pgx.Connect(context.Background(), cs)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(context.Background())
	var v T
	if err := c.QueryRow(context.Background(), sql).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

const journal = "SELECT string_agg(scriptname, ',' ORDER BY schemaversionsid) FROM demo.schema_versions"

func Test_ac180_3_migrate_db_sach_len_phien_ban_moi_nhat(t *testing.T) {
	cs := freshDB(t)
	if err := Migrate(context.Background(), cs, "demo", scripts); err != nil {
		t.Fatal(err)
	}
	if n := scalar[int64](t, cs, "SELECT count(*) FROM demo.schema_versions"); n != 2 {
		t.Fatalf("journal = %d dòng, muốn 2", n)
	}
	if n := scalar[int64](t, cs, "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'demo' AND table_name = 'item' AND column_name = 'note'"); n != 1 {
		t.Fatal("thiếu cột note của migration 0002")
	}
	if n := scalar[int64](t, cs, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'"); n != 0 {
		t.Fatal("không được tạo bảng ở public")
	}
}

func Test_ac180_4_nang_cap_giu_du_lieu_chay_lai_khong_doi(t *testing.T) {
	cs := freshDB(t)
	only0001 := filterFS{scripts, func(p string) bool {
		return !strings.HasPrefix(p, "scripts/migrations/") || strings.Contains(p, "0001_")
	}}
	if err := Migrate(context.Background(), cs, "demo", only0001); err != nil {
		t.Fatal(err)
	}
	exec(t, cs, "INSERT INTO item (name) VALUES ('rau cải')")

	if err := Migrate(context.Background(), cs, "demo", scripts); err != nil {
		t.Fatal(err)
	}
	if v := scalar[string](t, cs, "SELECT name FROM item"); v != "rau cải" {
		t.Fatalf("mất dữ liệu: %q", v)
	}
	before := scalar[string](t, cs, "SELECT string_agg(scriptname || applied::text, ',' ORDER BY schemaversionsid) FROM demo.schema_versions")
	if err := Migrate(context.Background(), cs, "demo", scripts); err != nil {
		t.Fatal(err)
	}
	if after := scalar[string](t, cs, "SELECT string_agg(scriptname || applied::text, ',' ORDER BY schemaversionsid) FROM demo.schema_versions"); after != before {
		t.Fatalf("chạy lại đổi journal: %q → %q", before, after)
	}
}

// Journal do DbUp (.NET) tạo trước đây: Go đọc đúng cột và không chạy lại script đã ghi (finding 595.2).
func TestJournalDbUpHienCoKhongChayLaiScriptCu(t *testing.T) {
	cs := freshDB(t)
	exec(t, cs, `CREATE TABLE demo.schema_versions (
	  schemaversionsid serial NOT NULL,
	  scriptname character varying(255) NOT NULL,
	  applied timestamp without time zone NOT NULL,
	  CONSTRAINT "PK_schema_versions_Id" PRIMARY KEY (schemaversionsid));
	CREATE TABLE item (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, name text NOT NULL);
	INSERT INTO demo.schema_versions (scriptname, applied) VALUES ('scripts/migrations/0001_create_item.sql', now());`)

	if err := Migrate(context.Background(), cs, "demo", scripts); err != nil {
		t.Fatal(err) // 0001 chạy lại sẽ lỗi vì bảng item đã có
	}
	if v := scalar[string](t, cs, journal); v != "scripts/migrations/0001_create_item.sql,scripts/migrations/0002_add_item_note.sql" {
		t.Fatalf("journal = %q", v)
	}
}

func TestScriptLoiTraLoiKhongGhiJournal(t *testing.T) {
	cs := freshDB(t)
	exec(t, cs, "CREATE TABLE item (id int)") // 0001 sẽ lỗi vì bảng đã có

	err := Migrate(context.Background(), cs, "demo", scripts)
	if err == nil || !strings.Contains(err.Error(), "scripts/migrations/0001_create_item.sql") {
		t.Fatalf("muốn lỗi nêu tên script 0001, nhận %v", err)
	}
	if n := scalar[int64](t, cs, "SELECT count(*) FROM demo.schema_versions"); n != 0 {
		t.Fatalf("journal ghi %d script dù lỗi", n)
	}
	// Post-Deployment không chạy sau lỗi.
	if v := scalar[string](t, cs, "SELECT string_agg(phase, ',' ORDER BY seq) FROM deploy_log"); v != "pre" {
		t.Fatalf("deploy_log = %q", v)
	}
}

func TestPreMigrationsPostPrePostChayMoiLanKhongGhiJournal(t *testing.T) {
	cs := freshDB(t)
	for range 2 {
		if err := Migrate(context.Background(), cs, "demo", scripts); err != nil {
			t.Fatal(err)
		}
	}
	// Post thấy cột note của 0002 ngay lần đầu → chạy sau Migrations; Pre tạo deploy_log trước mọi script khác.
	if v := scalar[string](t, cs, "SELECT string_agg(phase, ',' ORDER BY seq) FROM deploy_log"); v != "pre,post:true,pre,post:true" {
		t.Fatalf("deploy_log = %q", v)
	}
	if v := scalar[string](t, cs, journal); v != "scripts/migrations/0001_create_item.sql,scripts/migrations/0002_add_item_note.sql" {
		t.Fatalf("journal = %q", v)
	}
}

func TestRunIfRequested(t *testing.T) {
	cs := freshDB(t)
	t.Setenv(ConnEnv, "")
	if _, ok := RunIfRequested(nil, "demo", scripts); ok {
		t.Fatal("không có cờ thì không migrate")
	}
	if code, ok := RunIfRequested([]string{Flag}, "demo", scripts); !ok || code != 1 {
		t.Fatalf("thiếu %s phải exit 1, nhận %d %v", ConnEnv, code, ok)
	}
	t.Setenv(ConnEnv, cs)
	if code, ok := RunIfRequested([]string{Flag}, "demo", scripts); !ok || code != 0 {
		t.Fatalf("muốn exit 0, nhận %d %v", code, ok)
	}
	if n := scalar[int64](t, cs, "SELECT count(*) FROM demo.schema_versions"); n != 2 {
		t.Fatalf("journal = %d dòng", n)
	}
}

func TestSchemaKhongHopLeBiTuChoi(t *testing.T) {
	if err := Migrate(context.Background(), "postgres://x", `demo"; DROP`, scripts); err == nil {
		t.Fatal("schema lạ phải bị từ chối trước khi kết nối")
	}
}

// Script thật của mọi service (database/schemas/<svc>/) chạy được bằng migrator Go sau bootstrap thật,
// rồi chạy lại không đổi journal — bắt khác biệt với DbUp (dollar-quote, DO block, nhiều câu lệnh).
func TestScriptThatCuaMoiServiceChayDuoc(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "database")
	dirs, err := os.ReadDir(filepath.Join(root, "schemas"))
	if err != nil {
		t.Fatal(err)
	}
	var svcs []string
	pw := map[string]string{}
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(root, "schemas", d.Name(), "scripts", "migrations")); err == nil {
			svcs = append(svcs, d.Name())
			pw[d.Name()+"_migrator"], pw[d.Name()+"_app"] = "pw", "pw"
		}
	}
	boot, err := os.ReadFile(filepath.Join(root, "bootstrap", "bootstrap.sql"))
	if err != nil {
		t.Fatal(err)
	}
	pwJSON, _ := json.Marshal(pw)
	c, err := pgx.Connect(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(context.Background())
	for _, s := range [][2]string{{"minibox.services", strings.Join(svcs, ",")}, {"minibox.passwords", string(pwJSON)}, {"minibox.new_passwords", ""}} {
		if _, err := c.Exec(context.Background(), "SELECT set_config($1, $2, false)", s[0], s[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Exec(context.Background(), strings.Replace(string(boot), `\set ON_ERROR_STOP on`, "", 1)); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	for _, svc := range svcs {
		t.Run(svc, func(t *testing.T) {
			cs := withDB(t, admin, "minibox", svc+"_migrator")
			fsys := os.DirFS(filepath.Join(root, "schemas", svc))
			if err := Migrate(context.Background(), cs, svc, fsys); err != nil {
				t.Fatal(err)
			}
			q := "SELECT count(*) || ':' || string_agg(scriptname, ',' ORDER BY schemaversionsid) FROM " + pgx.Identifier{svc, "schema_versions"}.Sanitize()
			before := scalar[string](t, cs, q)
			if err := Migrate(context.Background(), cs, svc, fsys); err != nil {
				t.Fatal(err)
			}
			if after := scalar[string](t, cs, q); after != before {
				t.Fatalf("chạy lại đổi journal: %q → %q", before, after)
			}
		})
	}
}
