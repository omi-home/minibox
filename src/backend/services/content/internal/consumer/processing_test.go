package consumer

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// scriptedProcessor trả lần lượt các kết quả và ghi lại skip của từng lần gọi.
type scriptedProcessor struct {
	results []struct {
		id  string
		err error
	}
	skips [][]string
}

func (processor *scriptedProcessor) ProcessNext(_ context.Context, skip []string) (string, error) {
	processor.skips = append(processor.skips, slices.Clone(skip))
	result := processor.results[0]
	processor.results = processor.results[1:]
	return result.id, result.err
}

func TestWorkerHoanAnhLoiVaLayTiepViecKhac(t *testing.T) {
	processor := &scriptedProcessor{results: []struct {
		id  string
		err error
	}{{"u-1", errors.New("clamd sập")}, {"u-2", nil}, {"", nil}}}
	worker := NewProcessingWorker(processor, 0)
	for worker.step(context.Background()) {
	}
	if len(processor.skips) != 3 || len(processor.skips[0]) != 0 || !slices.Equal(processor.skips[1], []string{"u-1"}) || !slices.Equal(processor.skips[2], []string{"u-1"}) {
		t.Fatalf("skip: %v", processor.skips)
	}
	if worker.retries["u-1"].attempts != 1 {
		t.Fatalf("lần thử: %+v", worker.retries)
	}
}
