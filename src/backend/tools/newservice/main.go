// Command newservice sinh khung service Go từ template sống templates/service (spec §5.1, CR #595):
//
//	cd src/backend && go run ./tools/newservice -n <svc>
//
// Kết quả: services/<svc>/ (cmd, contracts, internal/{domain,app,store,api}), contracts/openapi/<svc>.yaml và
// database/schemas/<svc>/ (embed.go; migration + trạng thái đích nếu schema chưa có). Mọi chỗ "sample"/"Sample" đổi theo
// tên service; sau đó thay aggregate Sample bằng aggregate thật. Từ chối nếu services/<svc> đã có: port service .NET thì
// gỡ thư mục .NET cùng tên trong cùng PR trước khi sinh.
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

// goDirectivePattern lấy dòng `go <phiên bản>` của src/backend/go.mod để module schemas cùng phiên bản Go.
var goDirectivePattern = regexp.MustCompile(`(?m)^go \S+$`)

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
	// Module minibox/database/schemas chứa embed.go của mọi service; backend trỏ tới bằng replace.
	for _, arguments := range [][]string{
		{"mod", "edit", "-require=minibox/database/schemas@v0.0.0", "-replace=minibox/database/schemas=../../database/schemas"},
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
		return fmt.Errorf("%s đã có: port service .NET thì gỡ thư mục .NET cùng tên trước khi sinh", serviceDirectory)
	}
	specFile := filepath.Join(repositoryRoot, "contracts", "openapi", service+".yaml")
	if _, err := os.Stat(specFile); err == nil {
		return fmt.Errorf("%s đã có", specFile)
	}
	schemaDirectory := filepath.Join(repositoryRoot, "database", "schemas", service)
	_, statErr := os.Stat(schemaDirectory)
	schemaExists := statErr == nil
	schemasModule := filepath.Join(repositoryRoot, "database", "schemas", "go.mod")
	if _, err := os.Stat(schemasModule); err != nil {
		if err := os.MkdirAll(filepath.Dir(schemasModule), 0o755); err != nil {
			return err
		}
		backendModule, err := os.ReadFile(filepath.Join(repositoryRoot, "src", "backend", "go.mod"))
		if err != nil {
			return err
		}
		goDirective := goDirectivePattern.FindString(string(backendModule))
		if goDirective == "" {
			return fmt.Errorf("src/backend/go.mod thiếu dòng go")
		}
		module := "// Module nhúng script migration của các service Go (embed.go trong database/schemas/<svc>/), src/backend replace tới đây.\nmodule minibox/database/schemas\n\n" + goDirective + "\n"
		if err := os.WriteFile(schemasModule, []byte(module), 0o644); err != nil {
			return err
		}
	}

	replacer := strings.NewReplacer(
		"minibox/templates/service/database", "minibox/database/schemas/"+service,
		"minibox/templates/service", "minibox/services/"+service,
		// go:generate ở internal/api/gen và schema của sqlc ở internal/store: đường dẫn tương đối từ services/<svc>/.
		"../../../contracts/openapi.yaml", "../../../../../../../contracts/openapi/"+service+".yaml",
		"../../database/", "../../../../../../database/schemas/"+service+"/",
		strings.ToUpper(templateName[:1])+templateName[1:], pascalCase(service),
		templateName, service,
	)
	return fs.WalkDir(template, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasSuffix(name, ".gen.go") {
			return err
		}
		var target string
		switch {
		case name == "contracts/openapi.yaml":
			target = specFile
		case strings.HasPrefix(name, "database/"):
			// Schema đã có (port từ .NET): giữ nguyên migration và journal, chỉ thêm embed.go.
			if schemaExists && name != "database/embed.go" {
				return nil
			}
			target = filepath.Join(schemaDirectory, filepath.FromSlash(strings.ReplaceAll(strings.TrimPrefix(name, "database/"), templateName, service)))
		default:
			target = filepath.Join(serviceDirectory, filepath.FromSlash(strings.ReplaceAll(name, templateName, service)))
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
