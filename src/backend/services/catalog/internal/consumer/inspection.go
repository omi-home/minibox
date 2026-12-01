// Package consumer chứa việc nền của service catalog: InspectionWorker kiểm upload đang chờ kiểm quarantine (spec §7.1).
package consumer

import (
	"context"
	"log/slog"
	"time"
)

// Inspector kiểm một upload chờ kiểm có id ngoài skip; trả id đã nhặt (rỗng = hết việc). command.Uploads thoả.
type Inspector interface {
	InspectNext(ctx context.Context, skip []string) (string, error)
}

// InspectionWorker lấy việc từ chính bảng file_upload (status scanning) thay hàng đợi: lệnh báo xong chỉ đổi trạng thái trong
// transaction của nó, worker quét định kỳ nên không mất việc khi service khởi động lại. Upload kiểm lỗi (kho/ClamAV tạm sập)
// được hoãn theo backoff mũ (tối đa MaxBackoff) để không chặn upload khác.
// ponytail: backoff giữ trong bộ nhớ một tiến trình; nhiều instance vẫn đúng (SKIP LOCKED) nhưng mỗi instance tự đếm lần thử.
type InspectionWorker struct {
	inspector Inspector
	interval  time.Duration
	retries   map[string]retry
}

type retry struct {
	attempts int
	notUntil time.Time
}

// MaxBackoff là thời gian hoãn tối đa giữa hai lần thử lại một upload lỗi.
const MaxBackoff = time.Hour

// NewInspectionWorker tạo worker quét mỗi interval khi hết việc.
func NewInspectionWorker(inspector Inspector, interval time.Duration) *InspectionWorker {
	return &InspectionWorker{inspector: inspector, interval: interval, retries: map[string]retry{}}
}

// Run kiểm liên tục tới khi ctx bị huỷ; không dùng chung một worker cho nhiều goroutine.
func (worker *InspectionWorker) Run(ctx context.Context) {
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

// step kiểm một upload; trả true nếu vừa xử lý được việc (nên lấy tiếp ngay).
func (worker *InspectionWorker) step(ctx context.Context) bool {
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
	id, err := worker.inspector.InspectNext(ctx, skip)
	if err != nil {
		if ctx.Err() != nil {
			return false
		}
		if id == "" { // lỗi trước khi nhặt được upload (DB): chờ chu kỳ sau
			slog.ErrorContext(ctx, "lấy upload chờ kiểm lỗi", "error", err)
			return false
		}
		state := worker.retries[id]
		state.attempts++
		state.notUntil = now.Add(min(MaxBackoff, time.Second<<min(state.attempts, 12)))
		worker.retries[id] = state
		slog.ErrorContext(ctx, "kiểm upload lỗi, thử lại sau", "upload_id", id, "attempts", state.attempts, "error", err)
		return true
	}
	delete(worker.retries, id)
	return id != ""
}
