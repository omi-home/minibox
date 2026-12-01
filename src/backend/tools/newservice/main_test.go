package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const templateDirectory = "../../templates/service"

func readFile(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// newRepository tạo gốc repo tạm có src/backend/go.mod (generate lấy dòng go từ đây cho module schemas).
func newRepository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	backendModule := filepath.Join(root, "src", "backend", "go.mod")
	if err := os.MkdirAll(filepath.Dir(backendModule), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backendModule, []byte("module minibox\n\ngo 1.27.2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestGenerateDoiTenVaDuongDanTheoService(t *testing.T) {
	root := newRepository(t)
	if err := generate(os.DirFS(templateDirectory), root, "price_list"); err != nil {
		t.Fatal(err)
	}
	service := filepath.Join(root, "src", "backend", "services", "price_list")
	for _, name := range []string{
		filepath.Join(service, "cmd", "price_list", "main.go"),
		filepath.Join(service, "internal", "domain", "price_list.go"),
		filepath.Join(service, "internal", "app", "command", "create_price_list.go"),
		filepath.Join(service, "internal", "store", "queries", "price_list.sql"),
		filepath.Join(root, "contracts", "openapi", "price_list.yaml"),
		filepath.Join(root, "database", "schemas", "price_list", "embed.go"),
		filepath.Join(root, "database", "schemas", "price_list", "scripts", "migrations", "0004_price_list.sql"),
		filepath.Join(root, "database", "schemas", "price_list", "views", ".gitkeep"),
		filepath.Join(root, "database", "schemas", "go.mod"),
	} {
		if _, err := os.Stat(name); err != nil {
			t.Errorf("thiếu %s", name)
		}
	}
	err := filepath.WalkDir(root, func(name string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if strings.HasSuffix(name, ".gen.go") {
			t.Errorf("không chép code sinh: %s", name)
		}
		content := readFile(t, name)
		for _, leftover := range []string{"sample", "Sample", "minibox/templates/service"} {
			if strings.Contains(content, leftover) {
				t.Errorf("%s còn %q", name, leftover)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	main := readFile(t, filepath.Join(service, "cmd", "price_list", "main.go"))
	if !strings.Contains(main, `database "minibox/database/schemas/price_list"`) || !strings.Contains(main, `"minibox/services/price_list/internal/api"`) {
		t.Error("import của main.go chưa trỏ tới service mới")
	}
	if generate := readFile(t, filepath.Join(service, "internal", "api", "gen", "generate.go")); !strings.Contains(generate, "../../../../../../../contracts/openapi/price_list.yaml") {
		t.Errorf("go:generate chưa trỏ tới contracts/openapi/price_list.yaml:\n%s", generate)
	}
	if sqlc := readFile(t, filepath.Join(service, "internal", "store", "sqlc.yaml")); !strings.Contains(sqlc, "../../../../../../database/schemas/price_list/scripts/migrations/0004_price_list.sql") {
		t.Errorf("sqlc.yaml chưa trỏ tới migration của service:\n%s", sqlc)
	}
	if domain := readFile(t, filepath.Join(service, "internal", "domain", "price_list.go")); !strings.Contains(domain, "type PriceList struct") {
		t.Error("aggregate phải đổi thành PriceList")
	}
	if schemasModule := readFile(t, filepath.Join(root, "database", "schemas", "go.mod")); !strings.Contains(schemasModule, "\ngo 1.27.2\n") {
		t.Errorf("module schemas phải cùng phiên bản go với src/backend/go.mod:\n%s", schemasModule)
	}
	if security := readFile(t, filepath.Join(root, "database", "schemas", "price_list", "security", "audit_log.sql")); !strings.Contains(security, "FROM price_list_app") {
		t.Error("quyền phải thu khỏi role price_list_app")
	}

	if err := generate(os.DirFS(templateDirectory), root, "price_list"); err == nil {
		t.Fatal("service đã có phải bị từ chối")
	}
}

func TestGenerateGiuMigrationCuaSchemaDaCoKhiPortTuDotnet(t *testing.T) {
	root := newRepository(t)
	existing := filepath.Join(root, "database", "schemas", "localization", "scripts", "migrations", "0001_locale.sql")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("CREATE TABLE locale ();"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := generate(os.DirFS(templateDirectory), root, "localization"); err != nil {
		t.Fatal(err)
	}
	migrations, err := os.ReadDir(filepath.Dir(existing))
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 1 || migrations[0].Name() != "0001_locale.sql" {
		t.Fatalf("không được chép migration mẫu vào schema đã có: %v", migrations)
	}
	if _, err := os.Stat(filepath.Join(root, "database", "schemas", "localization", "embed.go")); err != nil {
		t.Fatal("schema đã có vẫn phải nhận embed.go")
	}
}

func TestGenerateTuChoiTenServiceSai(t *testing.T) {
	for _, name := range []string{"", "Order", "1order", "order-line", "order/../x"} {
		if err := generate(os.DirFS(templateDirectory), t.TempDir(), name); err == nil {
			t.Errorf("tên %q phải bị từ chối", name)
		}
	}
}

// Migration dùng chung của template là bản chép database/templates/*.sql (thay {{svc}}): sửa mẫu thì chép lại.
func TestMigrationTemplateKhopDatabaseTemplates(t *testing.T) {
	for migration, source := range map[string]string{
		"0001_audit-log.sql":       "audit-log.sql",
		"0002_idempotency-key.sql": "idempotency-key.sql",
		"0003_outbox-inbox.sql":    "outbox-inbox.sql",
	} {
		want := strings.ReplaceAll(readFile(t, filepath.Join("..", "..", "..", "..", "database", "templates", source)), "{{svc}}", templateName)
		got := readFile(t, filepath.Join(templateDirectory, "database", "scripts", "migrations", migration))
		if strings.ReplaceAll(got, "\r\n", "\n") != strings.ReplaceAll(want, "\r\n", "\n") {
			t.Errorf("templates/service/database/scripts/migrations/%s lệch database/templates/%s", migration, source)
		}
	}
}
