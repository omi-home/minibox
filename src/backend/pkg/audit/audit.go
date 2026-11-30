// Package audit ghi nhật ký chỉ-ghi-thêm audit_log trong cùng transaction với dữ liệu (spec §3.6, §4.5, §5.4).
//
// Write chỉ nhận ctx và Entry (không lộ pgx): gọi bên trong uow.Do, transaction lấy từ ctx.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"minibox/pkg/currentuser"
	"minibox/pkg/uow"
)

// Entry là một dòng audit.
type Entry struct {
	// Action là tên sự kiện, vd. "AccountRegistered".
	Action string
	// AggregateType và AggregateID chỉ đối tượng bị tác động.
	AggregateType string
	AggregateID   string
	// Payload được lưu dạng JSON: chỉ đưa trường cần cho truy vết, không đưa mật khẩu, token, mã OTP
	// hay PII không cần thiết (vd. id khách, không email/số điện thoại).
	Payload any
}

// SystemActor là actor ghi cho việc nền của hệ thống.
const SystemActor = "system"

type systemKey struct{}

// AsSystem đánh dấu ctx là việc nền (job, consumer không có người gọi): actor ghi là SystemActor.
func AsSystem(ctx context.Context) context.Context {
	return context.WithValue(ctx, systemKey{}, true)
}

// ErrNoActor: ctx không có người gọi đã xác thực và không được đánh dấu AsSystem.
var ErrNoActor = errors.New("audit: không xác định được người thực hiện")

// ErrNoTransaction: Write được gọi ngoài uow.Do.
var ErrNoTransaction = errors.New("audit: phải ghi trong uow.Do")

// Write ghi entry vào bảng audit_log của schema service, trong transaction của uow.Do đang mở ở ctx.
// actor là ID người gọi (currentuser), hoặc SystemActor nếu ctx qua AsSystem; còn lại trả ErrNoActor để request
// thiếu đăng nhập không bị ghi nhầm là hệ thống. Ngoài uow.Do trả ErrNoTransaction.
func Write(ctx context.Context, entry Entry) error {
	tx, ok := uow.Tx(ctx)
	if !ok {
		return ErrNoTransaction
	}
	actor := SystemActor
	if user, ok := currentuser.From(ctx); ok {
		actor = user.ID
	} else if ctx.Value(systemKey{}) == nil {
		return ErrNoActor
	}
	payload, err := json.Marshal(entry.Payload)
	if err != nil {
		return fmt.Errorf("audit: payload: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("audit: sinh id: %w", err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_log (id, occurred_at, actor, action, aggregate_type, aggregate_id, payload)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, time.Now().UTC(), actor, entry.Action, entry.AggregateType, entry.AggregateID, payload)
	if err != nil {
		return fmt.Errorf("audit: ghi: %w", err)
	}
	return nil
}
