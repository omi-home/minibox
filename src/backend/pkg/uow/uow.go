// Package uow là Unit of Work trên pgx (spec §5.3, §5.4): một transaction cho mọi repository, outbox và audit của một lệnh,
// commit đúng một lần.
//
// Tầng app chỉ thấy Do(ctx, work) với work nhận ctx, không thấy pgx; repository và adapter ở tầng store lấy transaction
// bằng Tx(ctx). Không gọi Commit tay ngoài gói này.
package uow

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// TransactionStarter mở transaction; *pgxpool.Pool và *pgx.Conn đều thoả.
type TransactionStarter interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// UnitOfWork chạy công việc trong transaction của database.
type UnitOfWork struct {
	database TransactionStarter
}

// New tạo UnitOfWork trên database (thường là pool của service, kết nối bằng role <svc>_app).
func New(database TransactionStarter) *UnitOfWork {
	return &UnitOfWork{database: database}
}

type transactionKey struct{}

// Do chạy work trong một transaction và commit nếu work trả nil; work trả lỗi hoặc panic thì rollback, lỗi/panic đi tiếp
// nguyên vẹn. ctx truyền vào work mang transaction (lấy bằng Tx). Nếu ctx đã mang transaction (vd. middleware
// idempotency mở trước), Do chạy work trong transaction đó và không commit: bên mở ngoài cùng quyết định.
func (unitOfWork *UnitOfWork) Do(ctx context.Context, work func(ctx context.Context) error) error {
	if _, inTransaction := Tx(ctx); inTransaction {
		return work(ctx)
	}
	return pgx.BeginFunc(ctx, unitOfWork.database, func(tx pgx.Tx) error {
		return work(context.WithValue(ctx, transactionKey{}, tx))
	})
}

// Tx trả transaction mà Do đang mở trong ctx; ok = false nếu ngoài Do. Chỉ tầng store dùng.
func Tx(ctx context.Context) (tx pgx.Tx, ok bool) {
	tx, ok = ctx.Value(transactionKey{}).(pgx.Tx)
	return tx, ok
}
