// Command newservice sinh khung service Go từ template sống templates/service (spec §5.1, CR #595):
//
//	cd src/backend && go run ./tools/newservice -n <svc>
//
// Kết quả: services/<svc>/ (cmd, contracts, internal/{domain,app,store,api}, database/ gồm embed.go, migration, trạng thái
// đích) và contracts/openapi/<svc>.yaml. Mọi chỗ "sample"/"Sample" đổi theo tên service; sau đó thay aggregate Sample
// bằng aggregate thật. Không chép database/patterns/ (mẫu SQL để chép tay). Từ chối nếu services/<svc> hoặc hợp đồng đã có.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// templateName là tên service/aggregate mẫu trong template, thay bằng tên service mới.
const templateName = "sample"

// serviceNamePattern giới hạn tên service: dùng làm schema PostgreSQL, role và tên gói Go.
var serviceNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func main() {
	name := flag.String("n", "", "tên service mới (^[a-z][a-z0-9_]*$)")
	flag.Parse()
	if err := run(*name); err != nil {
		fmt.Fprintln(os.Stderr, "newservice:", err)
		os.Exit(1)
	}
}

func run(service string) error {
	backend, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(backend, "templates", "service")); err != nil {
		return fmt.Errorf("chạy trong src/backend: %w", err)
	}
	repositoryRoot := filepath.Join(backend, "..", "..")
	if err := generate(os.DirFS(filepath.Join(backend, "templates", "service")), repositoryRoot, service); err != nil {
		return err
	}
	for _, arguments := range [][]string{
		{"mod", "tidy"},
		{"generate", "./services/" + service + "/..."},
	} {
		command := exec.Command("go", arguments...)
		command.Dir, command.Stdout, command.Stderr = backend, os.Stdout, os.Stderr
		if err := command.Run(); err != nil {
			return fmt.Errorf("go %s: %w", strings.Join(arguments, " "), err)
		}
	}
	fmt.Printf("đã sinh service %s: thay aggregate Sample, cập nhật routePermissions, quyền ở identity, rồi go test ./services/%s/...\n", service, service)
	return nil
}

// generate chép template (fs gốc là templates/service) vào repositoryRoot cho service. Không chép code sinh (*.gen.go):
// bên gọi chạy go generate sau khi chép.
func generate(template fs.FS, repositoryRoot, service string) error {
	if !serviceNamePattern.MatchString(service) {
		return fmt.Errorf("tên service %q phải khớp %s", service, serviceNamePattern)
	}
	serviceDirectory := filepath.Join(repositoryRoot, "src", "backend", "services", service)
	if _, err := os.Stat(serviceDirectory); err == nil {
		return fmt.Errorf("%s đã có", serviceDirectory)
	}
	specFile := filepath.Join(repositoryRoot, "contracts", "openapi", service+".yaml")
	if _, err := os.Stat(specFile); err == nil {
		return fmt.Errorf("%s đã có", specFile)
	}

	replacer := strings.NewReplacer(
		"minibox/templates/service", "minibox/services/"+service,
		// go:generate ở internal/api/gen: đường dẫn tương đối từ services/<svc>/ (sqlc trỏ ../../database/ nên giữ nguyên).
		"../../../contracts/openapi.yaml", "../../../../../../../contracts/openapi/"+service+".yaml",
		strings.ToUpper(templateName[:1])+templateName[1:], pascalCase(service),
		templateName, service,
	)
	return fs.WalkDir(template, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && name == "database/patterns" {
			return fs.SkipDir
		}
		if entry.IsDir() || strings.HasSuffix(name, ".gen.go") {
			return nil
		}
		target := filepath.Join(serviceDirectory, filepath.FromSlash(strings.ReplaceAll(name, templateName, service)))
		if name == "contracts/openapi.yaml" {
			target = specFile
		}
		content, err := fs.ReadFile(template, name)
		if err != nil {
			return err
		}
		if path.Base(name) != ".gitkeep" {
			content = []byte(replacer.Replace(string(content)))
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, content, 0o644)
	})
}

// pascalCase đổi "price_list" thành "PriceList" cho tên kiểu Go.
func pascalCase(service string) string {
	var builder strings.Builder
	for _, part := range strings.Split(service, "_") {
		if part != "" {
			builder.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return builder.String()
}
