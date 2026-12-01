package store

import (
	"context"
	"slices"
	"time"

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

// RefreshTokenRepository cài app.RefreshTokenRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái.
type RefreshTokenRepository struct{}

// GetForUpdate tải token theo bản băm bằng SELECT … FOR UPDATE.
func (RefreshTokenRepository) GetForUpdate(ctx context.Context, hash []byte) (*domain.RefreshToken, bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, false, err
	}
	row, err := queries.GetRefreshTokenForUpdate(ctx, hash)
	if ok, err := found(err); !ok {
		return nil, false, wrap("tải refresh token", err)
	}
	return domain.RestoreRefreshToken(domain.RefreshTokenState{Hash: row.TokenHash, FamilyID: row.FamilyID, AccountID: row.AccountID,
		AuthTime: row.AuthTime, AuthMethods: row.Amr, IssuedAt: row.IssuedAt, ExpiresAt: row.ExpiresAt,
		FamilyExpiresAt: timeOf(row.FamilyExpiresAt), UsedAt: timeOf(row.UsedAt), RevokedAt: timeOf(row.RevokedAt)}), true, nil
}

// Add chèn token mới.
func (RefreshTokenRepository) Add(ctx context.Context, token *domain.RefreshToken) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	state := token.State()
	return wrap("thêm refresh token", queries.InsertRefreshToken(ctx, db.InsertRefreshTokenParams{TokenHash: state.Hash, FamilyID: state.FamilyID,
		AccountID: state.AccountID, AuthTime: state.AuthTime, Amr: state.AuthMethods, IssuedAt: state.IssuedAt, ExpiresAt: state.ExpiresAt,
		FamilyExpiresAt: nullableTime(state.FamilyExpiresAt)}))
}

// MarkUsed lưu thời điểm token đã xoay.
func (RefreshTokenRepository) MarkUsed(ctx context.Context, token *domain.RefreshToken) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	state := token.State()
	return wrap("đánh dấu refresh token đã dùng", queries.MarkRefreshTokenUsed(ctx, db.MarkRefreshTokenUsedParams{TokenHash: state.Hash,
		UsedAt: nullableTime(state.UsedAt)}))
}

// RevokeFamily thu hồi mọi token chưa thu hồi của phiên.
func (RefreshTokenRepository) RevokeFamily(ctx context.Context, familyID string, now time.Time) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	return wrap("thu hồi phiên", queries.RevokeRefreshTokenFamily(ctx, db.RevokeRefreshTokenFamilyParams{FamilyID: familyID, RevokedAt: &now}))
}

// RevokeAccount thu hồi mọi token chưa thu hồi của tài khoản.
func (RefreshTokenRepository) RevokeAccount(ctx context.Context, accountID string, now time.Time) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	return wrap("thu hồi phiên của tài khoản", queries.RevokeAccountRefreshTokens(ctx, db.RevokeAccountRefreshTokensParams{AccountID: accountID,
		RevokedAt: &now}))
}

// RoleRepository cài app.RoleRepository và app.PermissionReader bằng sqlc trên transaction của uow.Do (đọc thấy phân công vừa
// ghi và khoá dòng của lệnh). Không giữ trạng thái.
type RoleRepository struct{}

// GetByCode tải vai trò kèm mã quyền.
func (RoleRepository) GetByCode(ctx context.Context, code string) (*domain.Role, bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, false, err
	}
	row, err := queries.GetRoleByCode(ctx, code)
	if ok, err := found(err); !ok {
		return nil, false, wrap("tải vai trò", err)
	}
	kind, err := domain.ParseKind(row.Kind)
	if err != nil {
		return nil, false, err
	}
	permissions, err := queries.ListRolePermissions(ctx, row.ID)
	if err != nil {
		return nil, false, wrap("tải quyền của vai trò", err)
	}
	return domain.RestoreRole(row.ID, row.Code, kind, permissions), true, nil
}

// Codes trả id → mã của mọi vai trò.
func (RoleRepository) Codes(ctx context.Context) (map[string]string, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := queries.ListRoleCodes(ctx)
	if err != nil {
		return nil, wrap("tải mã vai trò", err)
	}
	codes := make(map[string]string, len(rows))
	for _, row := range rows {
		codes[row.ID] = row.Code
	}
	return codes, nil
}

// ForAccount cài app.PermissionReader: phạm vi → mã quyền không trùng, sắp ordinal.
func (RoleRepository) ForAccount(ctx context.Context, accountID string) (map[string][]string, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := queries.ListAccountPermissions(ctx, accountID)
	if err != nil {
		return nil, wrap("đọc quyền hiệu lực", err)
	}
	permissions := map[string][]string{}
	for _, row := range rows {
		permissions[row.Scope] = append(permissions[row.Scope], row.PermissionCode)
	}
	for _, codes := range permissions {
		slices.Sort(codes) // ordinal, không phụ thuộc collation của database
	}
	return permissions, nil
}
