package api

import (
	"strings"
	"testing"

	"minibox/services/localization/internal/api/gen"
)

// Mọi operation trong hợp đồng phải khai quyền (hoặc public) ở routePermissions (route quên khai bị chặn 403 khi chạy, test bắt sớm);
// bảng không được thừa route không còn trong hợp đồng.
func TestMoiRouteCoQuyen(t *testing.T) {
	spec, err := gen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	inSpec := map[string]bool{}
	for path, pathItem := range spec.Paths.Map() {
		for method := range pathItem.Operations() {
			route := strings.ToUpper(method) + " " + path
			inSpec[route] = true
			if _, ok := routePermissions[route]; !ok {
				t.Errorf("route %s chưa khai quyền trong routePermissions", route)
			}
		}
	}
	for route := range routePermissions {
		if !inSpec[route] {
			t.Errorf("routePermissions có %s không còn trong hợp đồng", route)
		}
	}
}

func TestMatchesETagSoSanhYeuVaDanhSach(t *testing.T) {
	const etag = `"abc"`
	type testCase struct {
		header *string
		want   bool
	}
	value := func(text string) *string { return &text }
	for _, testCase := range []testCase{
		{nil, false},
		{value(`"abc"`), true},
		{value(`W/"abc"`), true},
		{value(`"x", "abc"`), true},
		{value(`*`), true},
		{value(`"x"`), false},
	} {
		if got := matchesETag(testCase.header, etag); got != testCase.want {
			t.Errorf("matchesETag(%v) = %v", testCase.header, got)
		}
	}
}
