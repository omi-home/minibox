package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNewSampleVaRenameGiuBatBienTen(t *testing.T) {
	type testCase struct {
		name    string
		input   string
		want    string
		wantErr error
	}
	for _, testCase := range []testCase{
		{"trim khoảng trắng", "  Hộp quà  ", "Hộp quà", nil},
		{"rỗng", "   ", "", ErrNameInvalid},
		{"đúng 200 ký tự Unicode", strings.Repeat("ạ", NameMaxLength), strings.Repeat("ạ", NameMaxLength), nil},
		{"quá 200 ký tự", strings.Repeat("a", NameMaxLength+1), "", ErrNameInvalid},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			sample, err := NewSample("id-1", testCase.input)
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("NewSample err = %v, muốn %v", err, testCase.wantErr)
			}
			if err == nil && (sample.Name() != testCase.want || sample.Version() != 1) {
				t.Fatalf("sample = %q v%d", sample.Name(), sample.Version())
			}

			existing := RestoreSample("id-1", "cũ", 3)
			err = existing.Rename(testCase.input)
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("Rename err = %v", err)
			}
			if err != nil && existing.Name() != "cũ" {
				t.Fatal("đổi tên lỗi không được làm đổi sample")
			}
		})
	}
}
