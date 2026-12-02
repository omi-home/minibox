package store

import (
	"context"
	"time"

	"minibox/services/identity/internal/domain"
	"minibox/services/identity/internal/store/db"
)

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

// RevokeOtherSessions thu hồi mọi token chưa thu hồi của tài khoản trừ phiên keepFamilyID.
func (RefreshTokenRepository) RevokeOtherSessions(ctx context.Context, accountID, keepFamilyID string, now time.Time) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	return wrap("thu hồi phiên khác của tài khoản", queries.RevokeAccountRefreshTokensExceptFamily(ctx,
		db.RevokeAccountRefreshTokensExceptFamilyParams{AccountID: accountID, RevokedAt: &now, FamilyID: keepFamilyID}))
}
