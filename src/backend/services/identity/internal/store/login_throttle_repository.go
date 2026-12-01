package store

import (
	"context"

	"minibox/services/identity/internal/domain"
	"minibox/services/identity/internal/store/db"
)

// LoginThrottleRepository cài app.LoginThrottleRepository: khoá tuần tự bằng pg_advisory_xact_lock theo key (khoá được cả khi chưa
// có dòng), ghi bằng upsert. Không giữ trạng thái: dùng chung an toàn.
type LoginThrottleRepository struct{}

// Lock lấy khoá advisory của key tới hết transaction rồi nạp bộ đếm (rỗng nếu chưa có dòng).
func (LoginThrottleRepository) Lock(ctx context.Context, key string) (*domain.LoginThrottle, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	if err := queries.LockThrottleKey(ctx, key); err != nil {
		return nil, wrap("khoá bộ đếm", err)
	}
	row, err := queries.GetThrottle(ctx, key)
	if ok, err := found(err); !ok {
		if err != nil {
			return nil, wrap("tải bộ đếm", err)
		}
		return domain.NewLoginThrottle(key), nil
	}
	return domain.RestoreLoginThrottle(row.Key, row.Failures, row.LastFailureAt, timeOf(row.LockedUntil)), nil
}

// Save thêm hoặc cập nhật bộ đếm.
func (LoginThrottleRepository) Save(ctx context.Context, throttle *domain.LoginThrottle) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	return wrap("ghi bộ đếm", queries.UpsertThrottle(ctx, db.UpsertThrottleParams{Key: throttle.Key(), Failures: throttle.Failures(),
		LastFailureAt: throttle.LastFailureAt(), LockedUntil: nullableTime(throttle.LockedUntil())}))
}
