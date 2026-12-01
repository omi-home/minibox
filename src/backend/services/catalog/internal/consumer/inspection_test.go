package consumer

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// scriptedInspector trả lần lượt các kết quả và ghi lại skip của từng lần gọi.
type scriptedInspector struct {
	results []struct {
		id  string
		err error
	}
	skips [][]string
}

func (inspector *scriptedInspector) InspectNext(_ context.Context, skip []string) (string, error) {
	inspector.skips = append(inspector.skips, slices.Clone(skip))
	result := inspector.results[0]
	inspector.results = inspector.results[1:]
	return result.id, result.err
}

func TestWorkerHoanUploadLoiVaLayTiepViecKhac(t *testing.T) {
	inspector := &scriptedInspector{results: []struct {
		id  string
		err error
	}{{"u-1", errors.New("clamd sập")}, {"u-2", nil}, {"", nil}}}
	worker := NewInspectionWorker(inspector, 0)
	for worker.step(context.Background()) {
	}
	if len(inspector.skips) != 3 || len(inspector.skips[0]) != 0 || !slices.Equal(inspector.skips[1], []string{"u-1"}) || !slices.Equal(inspector.skips[2], []string{"u-1"}) {
		t.Fatalf("skip: %v", inspector.skips)
	}
	if worker.retries["u-1"].attempts != 1 {
		t.Fatalf("lần thử: %+v", worker.retries)
	}
}
