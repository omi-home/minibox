// Kiểm hợp đồng spec-first (spec §6.5, CR #595): mọi OpenAPI trong contracts/openapi sinh được code Go bằng oapi-codegen
// (bản ghim ở go.mod), và `go generate ./...` không làm đổi code sinh đã commit.
package codegencheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const moduleRoot = "../.."

var contractsDirectory = filepath.Join(moduleRoot, "..", "..", "contracts", "openapi")

func run(t *testing.T, directory string, name string, arguments ...string) string {
	t.Helper()
	command := exec.Command(name, arguments...)
	command.Dir = directory
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(arguments, " "), err, output)
	}
	return string(output)
}

// .json là hợp đồng do service .NET sinh lúc build, chuyển thành .yaml viết tay khi port service đó sang Go.
func TestMoiOpenAPISinhDuocServerVaClientGo(t *testing.T) {
	entries, err := os.ReadDir(contractsDirectory)
	if err != nil {
		t.Fatal(err)
	}
	specs := 0
	for _, entry := range entries {
		extension := filepath.Ext(entry.Name())
		if extension != ".yaml" && extension != ".json" {
			continue
		}
		specs++
		spec, _ := filepath.Abs(filepath.Join(contractsDirectory, entry.Name()))
		t.Run(entry.Name(), func(t *testing.T) {
			run(t, moduleRoot, "go", "tool", "oapi-codegen", "-generate", "types,std-http-server,strict-server", "-package", "gen", spec)
			run(t, moduleRoot, "go", "tool", "oapi-codegen", "-generate", "types,client", "-package", "client", spec)
		})
	}
	if specs == 0 {
		t.Fatal("contracts/openapi không có hợp đồng nào")
	}
}

func TestGoGenerateKhongDoiCodeSinhDaCommit(t *testing.T) {
	run(t, moduleRoot, "go", "generate", "./...")
	// So với index như contracts/tests/openapi.test.mjs: bản đã stage coi như đã commit.
	changed := run(t, moduleRoot, "git", "diff", "--name-only", "--", ".") +
		run(t, moduleRoot, "git", "ls-files", "--others", "--exclude-standard", "--", ".")
	var drift []string
	for _, line := range strings.Split(changed, "\n") {
		if strings.HasSuffix(strings.TrimSpace(line), ".gen.go") {
			drift = append(drift, line)
		}
	}
	if len(drift) > 0 {
		t.Fatalf("code sinh lệch contracts/openapi — chạy `go generate ./...` trong src/backend rồi commit:\n%s", strings.Join(drift, "\n"))
	}
}
