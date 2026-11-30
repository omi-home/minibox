package quantity

import (
	"errors"
	"testing"
)

func must(t *testing.T, milli int64, unit string) Quantity {
	t.Helper()
	created, err := New(milli, unit)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func TestDonViChuanHoa(t *testing.T) {
	first, second := must(t, 1250, "Kg "), must(t, 750, " kg")
	sum, err := first.Add(second)
	if err != nil || sum.Milli() != 2000 || sum.Unit() != "kg" {
		t.Fatalf("%v %v", sum, err)
	}
	if _, err := New(1, "  "); err == nil {
		t.Fatal("đơn vị rỗng phải lỗi")
	}
}

func TestLoi(t *testing.T) {
	if _, err := New(-1, "kg"); !errors.Is(err, ErrNegative) {
		t.Fatal(err)
	}
	if _, err := must(t, 1, "kg").Add(must(t, 1, "hộp")); !errors.Is(err, ErrUnitMismatch) {
		t.Fatal(err)
	}
	if _, err := must(t, 1, "kg").Sub(must(t, 2, "kg")); !errors.Is(err, ErrNegative) {
		t.Fatal(err)
	}
	if difference, err := must(t, 5, "kg").Sub(must(t, 2, "kg")); err != nil || difference.Milli() != 3 {
		t.Fatal(difference, err)
	}
}
