// Package store cài các port của app bằng pgx + sqlc (spec §5.1): repository aggregate (trong uow.Do, transaction lấy bằng
// uow.Tx) và read query chiếu thẳng DTO. Chỉ query có tham số, không ghép chuỗi SQL.
package store

//go:generate go tool sqlc generate

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"minibox/pkg/uow"
	"minibox/services/catalog/internal/domain"
	"minibox/services/catalog/internal/store/db"
)

// ErrNoTransaction là lỗi khi repository được gọi ngoài uow.Do.
var ErrNoTransaction = errors.New("store: phải chạy trong uow.Do")

// queriesInTransaction trả query sqlc chạy trên transaction mà uow.Do đang mở ở ctx.
func queriesInTransaction(ctx context.Context) (*db.Queries, error) {
	tx, ok := uow.Tx(ctx)
	if !ok {
		return nil, ErrNoTransaction
	}
	return db.New(tx), nil
}

// uniqueViolation là SQLSTATE khi ghi trùng khoá unique.
const uniqueViolation = "23505"

// writeError trả taken khi err là unique_violation trên constraint (hai lệnh song song cùng lọt bước kiểm trước khi ghi, finding
// 595.52), ngược lại bọc err với action; err nil trả nil.
func writeError(err error, constraint string, taken error, action string) error {
	if err == nil {
		return nil
	}
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == uniqueViolation && postgresError.ConstraintName == constraint {
		return taken
	}
	return fmt.Errorf("store: %s: %w", action, err)
}

// nullable đổi chuỗi rỗng (quy ước "không có" của domain) thành NULL của cột.
func nullable(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// valueOf đổi NULL thành chuỗi rỗng.
func valueOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// slugKeys trả khoá "locale slug" của các bản dịch cho query *SlugTaken.
func slugKeys(texts []domain.Translation) []string {
	keys := make([]string, 0, len(texts))
	for _, text := range texts {
		keys = append(keys, text.Locale+" "+text.Slug)
	}
	return keys
}
