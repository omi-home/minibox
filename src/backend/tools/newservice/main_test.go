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

func Test_ac174_5_ac193_3_generate_doi_ten_va_duong_dan_theo_service(t *testing.T) {
	root := t.TempDir()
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
		filepath.Join(service, "database", "embed.go"),
		filepath.Join(service, "database", "scripts", "migrations", "0004_price_list.sql"),
		filepath.Join(service, "database", "views", ".gitkeep"),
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
	if !strings.Contains(main, `"minibox/services/price_list/database"`) || !strings.Contains(main, `"minibox/services/price_list/internal/api"`) {
		t.Error("import của main.go chưa trỏ tới service mới")
	}
	if generate := readFile(t, filepath.Join(service, "internal", "api", "gen", "generate.go")); !strings.Contains(generate, "../../../../../../../contracts/openapi/price_list.yaml") {
		t.Errorf("go:generate chưa trỏ tới contracts/openapi/price_list.yaml:\n%s", generate)
	}
	if sqlc := readFile(t, filepath.Join(service, "internal", "store", "sqlc.yaml")); !strings.Contains(sqlc, "../../database/scripts/migrations/0004_price_list.sql") {
		t.Errorf("sqlc.yaml chưa trỏ tới migration của service:\n%s", sqlc)
	}
	if domain := readFile(t, filepath.Join(service, "internal", "domain", "price_list.go")); !strings.Contains(domain, "type PriceList struct") {
		t.Error("aggregate phải đổi thành PriceList")
	}
	if _, err := os.Stat(filepath.Join(service, "database", "patterns")); err == nil {
		t.Error("không chép mẫu patterns/ vào service")
	}
	if _, err := os.Stat(filepath.Join(root, "database")); err == nil {
		t.Error("không sinh gì ở database/ gốc repo")
	}
	if security := readFile(t, filepath.Join(service, "database", "security", "audit_log.sql")); !strings.Contains(security, "FROM price_list_app") {
		t.Error("quyền phải thu khỏi role price_list_app")
	}

	if err := generate(os.DirFS(templateDirectory), root, "price_list"); err == nil {
		t.Fatal("service đã có phải bị từ chối")
	}
}

func TestGenerateTuChoiTenServiceSai(t *testing.T) {
	for _, name := range []string{"", "Order", "1order", "order-line", "order/../x"} {
		if err := generate(os.DirFS(templateDirectory), t.TempDir(), name); err == nil {
			t.Errorf("tên %q phải bị từ chối", name)
		}
	}
}
