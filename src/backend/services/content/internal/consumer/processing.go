// Package consumer chứa việc nền của service content: ProcessingWorker kiểm + xử lý ảnh đang chờ xử lý (spec §7.1).
package consumer

import (
	"context"
	"log/slog"
	"time"
)

// Processor kiểm + xử lý một ảnh chờ xử lý có id ngoài skip; trả id đã nhặt (rỗng = hết việc). command.Media thoả.
type Processor interface {
	ProcessNext(ctx context.Context, skip []string) (string, error)
}

// ProcessingWorker lấy việc từ chính bảng media_image (status processing) thay hàng đợi: lệnh báo xong chỉ đổi trạng thái trong
// transaction của nó, worker quét định kỳ nên không mất việc khi service khởi động lại. Ảnh xử lý lỗi (kho/ClamAV tạm sập)
// được hoãn theo backoff mũ (tối đa MaxBackoff) để không chặn ảnh khác.
// ponytail: chép từ catalog InspectionWorker (#623); tách pkg khi service thứ ba cần. Backoff giữ trong bộ nhớ một tiến trình; nhiều instance vẫn đúng (SKIP LOCKED) nhưng mỗi instance tự đếm lần thử.
type ProcessingWorker struct {
	processor Processor
	interval  time.Duration
	retries   map[string]retry
}

type retry struct {
	attempts int
	notUntil time.Time
}

// MaxBackoff là thời gian hoãn tối đa giữa hai lần thử lại một ảnh lỗi.
const MaxBackoff = time.Hour

// NewProcessingWorker tạo worker quét mỗi interval khi hết việc.
func NewProcessingWorker(processor Processor, interval time.Duration) *ProcessingWorker {
	return &ProcessingWorker{processor: processor, interval: interval, retries: map[string]retry{}}
}

// Run kiểm liên tục tới khi ctx bị huỷ; không dùng chung một worker cho nhiều goroutine.
func (worker *ProcessingWorker) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		for worker.step(ctx) && ctx.Err() == nil {
		}
		timer.Reset(worker.interval)
	}
}

// step xử lý một ảnh; trả true nếu vừa xử lý được việc (nên lấy tiếp ngay).
func (worker *ProcessingWorker) step(ctx context.Context) bool {
	now := time.Now()
	skip := make([]string, 0, len(worker.retries))
	for id, state := range worker.retries {
		switch {
		case now.Before(state.notUntil):
			skip = append(skip, id)
		case now.Sub(state.notUntil) > MaxBackoff: // worker khác đã xử lý xong
			delete(worker.retries, id)
		}
	}
	id, err := worker.processor.ProcessNext(ctx, skip)
	if err != nil {
		if ctx.Err() != nil {
			return false
		}
		if id == "" { // lỗi trước khi nhặt được ảnh (DB): chờ chu kỳ sau
			slog.ErrorContext(ctx, "lấy ảnh chờ xử lý lỗi", "error", err)
			return false
		}
		state := worker.retries[id]
		state.attempts++
		state.notUntil = now.Add(min(MaxBackoff, time.Second<<min(state.attempts, 12)))
		worker.retries[id] = state
		slog.ErrorContext(ctx, "xử lý ảnh lỗi, thử lại sau", "media_id", id, "attempts", state.attempts, "error", err)
		return true
	}
	delete(worker.retries, id)
	return id != ""
}
