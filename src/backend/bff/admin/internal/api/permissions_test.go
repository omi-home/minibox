package api

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"testing"
)

func jwt(t *testing.T, claims map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	return "h." + base64.RawURLEncoding.EncodeToString(payload) + ".s"
}

func TestQuyenDocTuAccessTokenFailClosed(t *testing.T) {
	encoded, _ := json.Marshal(map[string][]string{"*": {"audit.log.read"}})
	for _, testCase := range []struct {
		name  string
		token string
		want  map[string][]string
	}{
		{"object", jwt(t, map[string]any{"perms": map[string][]string{"*": {"audit.log.read"}}}), map[string][]string{"*": {"audit.log.read"}}},
		{"chuỗi JSON", jwt(t, map[string]any{"perms": string(encoded)}), map[string][]string{"*": {"audit.log.read"}}},
		{"phạm vi sai dạng và null bị bỏ", jwt(t, map[string]any{"perms": map[string]any{"*": "audit.log.read", "wh:2": []any{nil, "x.y.z"}}}),
			map[string][]string{"wh:2": {"x.y.z"}}},
		{"không có perms", jwt(t, map[string]any{}), map[string][]string{}},
		{"không phải JWT", "khong-phai-jwt", map[string][]string{}},
		{"rỗng", "", map[string][]string{}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := permissionsOf(testCase.token); !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("có %v, mong %v", got, testCase.want)
			}
		})
	}
}
