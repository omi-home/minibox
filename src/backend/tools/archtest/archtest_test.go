// Kiểm luật phụ thuộc Clean Architecture của backend Go (spec §5.1, §5.3) trên đồ thị `go list -deps -json ./...`.
// Gói internal/ của Go đã chặn import chéo internal giữa service; test này chặn phần còn lại: tầng trong kéo thư viện
// hạ tầng, api gọi thẳng store, service import gói không phải contracts của service khác, pkg phụ thuộc nghiệp vụ.
package archtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type listedPackage struct {
	ImportPath string
	Standard   bool
	Imports    []string
	Deps       []string
}

const modulePath = "minibox"

// purePackages là nhóm pkg thuần (spec §5.3): chỉ stdlib và lẫn nhau.
var purePackages = []string{"minibox/pkg/apperr", "minibox/pkg/money", "minibox/pkg/quantity", "minibox/pkg/currentuser", "minibox/pkg/authz"}

// domainPackages là pkg thuần mà domain được import (currentuser, authz chỉ từ app trở ra).
var domainPackages = []string{"minibox/pkg/apperr", "minibox/pkg/money", "minibox/pkg/quantity"}

// appExtraPackages là gói ngoài pkg thuần mà app được import: uow (chỉ Do), audit (chỉ Write), uuid (sinh UUIDv7).
var appExtraPackages = []string{"minibox/pkg/uow", "minibox/pkg/audit", "github.com/google/uuid"}

// componentPattern tách gói của service/BFF/gateway thành gốc (vd. minibox/services/order) và đường dẫn trong gốc.
// templates/service là service mẫu, chịu cùng luật.
var componentPattern = regexp.MustCompile(`^(minibox/(?:services/[^/]+|bff/[^/]+|gateway|templates/service))(?:/(.*))?$`)

// servicePattern nhận gói thuộc một service (để kiểm import chéo service).
var servicePattern = regexp.MustCompile(`^(minibox/(?:services/[^/]+|templates/service))(?:/(.*))?$`)

func hasPrefixPath(importPath, prefix string) bool {
	return importPath == prefix || strings.HasPrefix(importPath, prefix+"/")
}

// violations trả mọi vi phạm luật import trong packages (đã gồm cả gói phụ thuộc để biết gói nào là stdlib).
func violations(packages []listedPackage) []string {
	standard := map[string]bool{}
	for _, listed := range packages {
		standard[listed.ImportPath] = listed.Standard
	}
	isAllowed := func(importPath string, allowed []string, ownPrefixes ...string) bool {
		if standard[importPath] || slices.Contains(allowed, importPath) {
			return true
		}
		for _, prefix := range ownPrefixes {
			if hasPrefixPath(importPath, prefix) {
				return true
			}
		}
		return false
	}
	var found []string
	report := func(listed listedPackage, format string, arguments ...any) {
		found = append(found, listed.ImportPath+": "+fmt.Sprintf(format, arguments...))
	}
	for _, listed := range packages {
		if listed.Standard || !hasPrefixPath(listed.ImportPath, modulePath) {
			continue
		}
		switch {
		case slices.Contains(purePackages, listed.ImportPath):
			for _, dependency := range listed.Deps {
				if !isAllowed(dependency, purePackages) {
					report(listed, "gói pkg thuần phụ thuộc %s (chỉ stdlib và pkg thuần)", dependency)
				}
			}
			continue
		case hasPrefixPath(listed.ImportPath, "minibox/pkg"):
			for _, imported := range listed.Imports {
				if componentPattern.MatchString(imported) {
					report(listed, "pkg không được import nghiệp vụ %s", imported)
				}
			}
			continue
		}
		match := componentPattern.FindStringSubmatch(listed.ImportPath)
		if match == nil {
			continue
		}
		root, inside := match[1], match[2]
		switch {
		case hasPrefixPath(inside, "internal/domain"):
			for _, dependency := range listed.Deps {
				if !isAllowed(dependency, domainPackages, root+"/internal/domain") {
					report(listed, "domain phụ thuộc %s (chỉ stdlib và apperr/money/quantity)", dependency)
				}
			}
		case hasPrefixPath(inside, "internal/app"):
			for _, imported := range listed.Imports {
				otherContracts := servicePattern.FindStringSubmatch(imported)
				if isAllowed(imported, append(slices.Clone(purePackages), appExtraPackages...), root+"/internal/domain", root+"/internal/app", root+"/contracts") ||
					otherContracts != nil && hasPrefixPath(otherContracts[2], "contracts") {
					continue
				}
				report(listed, "app import %s (chỉ domain, pkg thuần, uow, audit, contracts)", imported)
			}
		case hasPrefixPath(inside, "internal/api"), hasPrefixPath(inside, "internal/consumer"):
			for _, imported := range listed.Imports {
				if hasPrefixPath(imported, root+"/internal/store") {
					report(listed, "api/consumer không được import store %s", imported)
				}
			}
		case hasPrefixPath(inside, "contracts"):
			for _, dependency := range listed.Deps {
				if !standard[dependency] {
					report(listed, "contracts chỉ dùng stdlib, có %s", dependency)
				}
			}
		case hasPrefixPath(inside, "internal/store"), hasPrefixPath(inside, "internal/integrations"),
			hasPrefixPath(inside, "internal/clients"), hasPrefixPath(inside, "cmd"), inside == "database":
			// Chỉ chịu luật import chéo service bên dưới (database: embed migration của template).
		default:
			report(listed, "gói không khớp bố cục cmd/, contracts/, internal/{domain,app,store,integrations,api,consumer,clients}/")
		}
		for _, imported := range listed.Imports {
			other := servicePattern.FindStringSubmatch(imported)
			if other != nil && other[1] != root && !hasPrefixPath(other[2], "contracts") {
				report(listed, "chỉ được import contracts của service khác, có %s", imported)
			}
		}
	}
	return found
}

func Test_ac193_1_ac455_2_luat_phu_thuoc_cua_backend(t *testing.T) {
	command := exec.Command("go", "list", "-deps", "-json", "./...")
	command.Dir = "../.."
	output, err := command.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	var packages []listedPackage
	decoder := json.NewDecoder(bytes.NewReader(output))
	for decoder.More() {
		var listed listedPackage
		if err := decoder.Decode(&listed); err != nil {
			t.Fatal(err)
		}
		packages = append(packages, listed)
	}
	if !slices.ContainsFunc(packages, func(listed listedPackage) bool { return listed.ImportPath == "minibox/templates/service/internal/app" }) {
		t.Fatal("go list không thấy template service: kiểm đường dẫn chạy")
	}
	for _, violation := range violations(packages) {
		t.Error(violation)
	}
}

func Test_ac193_1_ac193_2_ac455_2_violations_bat_tung_luat(t *testing.T) {
	standard := []listedPackage{
		{ImportPath: "context", Standard: true}, {ImportPath: "net/http", Standard: true},
	}
	type testCase struct {
		name    string
		listed  listedPackage
		message string
	}
	for _, testCase := range []testCase{
		{"pkg thuần kéo pgx", listedPackage{ImportPath: "minibox/pkg/authz", Deps: []string{"context", "github.com/jackc/pgx/v5"}}, "gói pkg thuần phụ thuộc github.com/jackc/pgx/v5"},
		{"pkg import service", listedPackage{ImportPath: "minibox/pkg/outbox", Imports: []string{"minibox/services/order/contracts"}}, "pkg không được import nghiệp vụ"},
		{"domain kéo uow", listedPackage{ImportPath: "minibox/services/order/internal/domain", Deps: []string{"net/http", "minibox/pkg/uow"}}, "domain phụ thuộc minibox/pkg/uow"},
		{"domain dùng currentuser", listedPackage{ImportPath: "minibox/services/order/internal/domain", Deps: []string{"minibox/pkg/currentuser"}}, "domain phụ thuộc minibox/pkg/currentuser"},
		{"app import pgx", listedPackage{ImportPath: "minibox/services/order/internal/app/command", Imports: []string{"github.com/jackc/pgx/v5"}}, "app import github.com/jackc/pgx/v5"},
		{"app import outbox", listedPackage{ImportPath: "minibox/services/order/internal/app", Imports: []string{"minibox/pkg/outbox"}}, "app import minibox/pkg/outbox"},
		{"api import store", listedPackage{ImportPath: "minibox/services/order/internal/api", Imports: []string{"minibox/services/order/internal/store"}}, "api/consumer không được import store"},
		{"consumer import store", listedPackage{ImportPath: "minibox/services/order/internal/consumer", Imports: []string{"minibox/services/order/internal/store/db"}}, "api/consumer không được import store"},
		{"contracts dùng uuid", listedPackage{ImportPath: "minibox/services/order/contracts", Deps: []string{"github.com/google/uuid"}}, "contracts chỉ dùng stdlib"},
		{"import cmd service khác", listedPackage{ImportPath: "minibox/services/order/internal/store", Imports: []string{"minibox/services/catalog/cmd/catalog"}}, "chỉ được import contracts của service khác"},
		{"gói lạc bố cục", listedPackage{ImportPath: "minibox/services/order/internal/helpers"}, "gói không khớp bố cục"},
		{"bff import ruột service", listedPackage{ImportPath: "minibox/bff/shop/internal/clients", Imports: []string{"minibox/services/catalog/internal/app"}}, "chỉ được import contracts của service khác"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			found := violations(append(slices.Clone(standard), testCase.listed))
			if len(found) != 1 || !strings.Contains(found[0], testCase.message) {
				t.Fatalf("muốn đúng một vi phạm chứa %q, có %v", testCase.message, found)
			}
		})
	}

	allowed := []listedPackage{
		{ImportPath: "minibox/services/order/internal/app/command", Imports: []string{"context", "minibox/pkg/authz", "minibox/pkg/uow", "minibox/pkg/audit",
			"github.com/google/uuid", "minibox/services/order/internal/domain", "minibox/services/order/internal/app", "minibox/services/catalog/contracts"}},
		{ImportPath: "minibox/services/order/internal/api", Imports: []string{"minibox/services/order/internal/app/command", "minibox/pkg/httpx"}},
		{ImportPath: "minibox/services/order/cmd/order", Imports: []string{"minibox/services/order/internal/store", "minibox/pkg/outbox"}},
		{ImportPath: "minibox/bff/shop/internal/clients/catalog", Imports: []string{"minibox/services/catalog/contracts"}},
	}
	if found := violations(append(slices.Clone(standard), allowed...)); len(found) != 0 {
		t.Fatalf("import hợp lệ bị báo: %v", found)
	}
}
