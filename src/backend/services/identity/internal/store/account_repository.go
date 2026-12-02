package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"minibox/pkg/uow"
	"minibox/services/identity/internal/domain"
	"minibox/services/identity/internal/store/db"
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

// nullable đổi chuỗi rỗng (quy ước "không có" của domain) thành NULL.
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

// nullableTime đổi time zero thành NULL.
func nullableTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

// timeOf đổi NULL thành time zero.
func timeOf(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return *value
}

// found chuyển lỗi pgx.ErrNoRows thành found = false.
func found(err error) (bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// AccountRepository cài app.AccountRepository bằng sqlc trên transaction của uow.Do: tải tài khoản cùng mọi bảng con, ghi
// bảng con 1–1 bằng upsert/xoá, mã khôi phục ghi lại toàn bộ, phân công và liên kết chỉ ghi phần thay đổi (mỗi dòng
// role_assignment đổi kích hoạt trigger thu hồi phiên). Không giữ trạng thái: dùng chung an toàn.
type AccountRepository struct{}

// GetForUpdate tải tài khoản bằng SELECT … FOR UPDATE cùng các bảng con.
func (AccountRepository) GetForUpdate(ctx context.Context, id string) (*domain.Account, bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, false, err
	}
	row, err := queries.GetAccountForUpdate(ctx, id)
	if ok, err := found(err); !ok {
		return nil, false, wrap("tải tài khoản", err)
	}
	kind, err := domain.ParseKind(row.Kind)
	if err != nil {
		return nil, false, err
	}
	state := domain.AccountState{ID: row.ID, Kind: kind, Email: valueOf(row.Email), Username: valueOf(row.Username),
		PasswordHash: valueOf(row.PasswordHash), EmailVerifiedAt: timeOf(row.EmailVerifiedAt), Locale: valueOf(row.Locale),
		TimeZone: row.TimeZone, FullName: valueOf(row.FullName), Phone: valueOf(row.Phone), Version: row.Version}
	if err := loadParts(ctx, queries, &state); err != nil {
		return nil, false, err
	}
	return domain.RestoreAccount(state), true, nil
}

// loadParts nạp MFA, mã khôi phục, mã xác minh, link đặt lại, yêu cầu liên kết, phân công và liên kết của state.ID.
func loadParts(ctx context.Context, queries *db.Queries, state *domain.AccountState) error {
	id := state.ID
	if mfa, err := queries.GetMFA(ctx, id); err == nil {
		state.MFA = &domain.MFA{SecretEncrypted: mfa.SecretEnc, ConfirmedAt: timeOf(mfa.ConfirmedAt)}
		if mfa.LastUsedStep != nil {
			state.MFA.LastUsedStep, state.MFA.HasLastUsedStep = *mfa.LastUsedStep, true
		}
	} else if _, err := found(err); err != nil {
		return wrap("tải MFA", err)
	}
	codes, err := queries.ListRecoveryCodes(ctx, id)
	if err != nil {
		return wrap("tải mã khôi phục", err)
	}
	for _, code := range codes {
		state.RecoveryCodes = append(state.RecoveryCodes, domain.RecoveryCode{Hash: code.CodeHash, UsedAt: timeOf(code.UsedAt)})
	}
	if verification, err := queries.GetEmailVerification(ctx, id); err == nil {
		state.EmailVerification = &domain.EmailVerification{CodeHash: verification.CodeHash, TokenHash: verification.TokenHash,
			ExpiresAt: verification.ExpiresAt, FailedAttempts: verification.FailedAttempts}
	} else if _, err := found(err); err != nil {
		return wrap("tải mã xác minh", err)
	}
	if reset, err := queries.GetPasswordReset(ctx, id); err == nil {
		state.PasswordReset = &domain.PasswordReset{TokenHash: reset.TokenHash, ExpiresAt: reset.ExpiresAt}
	} else if _, err := found(err); err != nil {
		return wrap("tải link đặt lại", err)
	}
	if request, err := queries.GetExternalLinkRequest(ctx, id); err == nil {
		state.ExternalLinkRequest = &domain.ExternalLinkRequest{Provider: request.Provider, Subject: request.Subject,
			TokenHash: request.TokenHash, CodeHash: request.CodeHash, ExpiresAt: request.ExpiresAt,
			FailedAttempts: request.FailedAttempts, CodesSent: request.CodesSent}
	} else if _, err := found(err); err != nil {
		return wrap("tải yêu cầu liên kết", err)
	}
	assignments, err := queries.ListAssignments(ctx, id)
	if err != nil {
		return wrap("tải phân công", err)
	}
	for _, assignment := range assignments {
		state.Assignments = append(state.Assignments, domain.Assignment{RoleID: assignment.RoleID, Scope: assignment.Scope,
			GrantedBy: valueOf(assignment.GrantedBy)})
	}
	logins, err := queries.ListExternalLogins(ctx, id)
	if err != nil {
		return wrap("tải liên kết", err)
	}
	for _, login := range logins {
		state.ExternalLogins = append(state.ExternalLogins, domain.ExternalLogin{Provider: login.Provider, Subject: login.Subject})
	}
	return nil
}

func wrap(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("store: %s: %w", action, err)
}

// findID chạy query tìm id, chuyển "không có dòng" thành found = false.
func findID(ctx context.Context, action string, find func(*db.Queries) (string, error)) (string, bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return "", false, err
	}
	id, err := find(queries)
	ok, err := found(err)
	return id, ok, wrap(action, err)
}

// FindIDByLogin tìm theo email hoặc username đã chuẩn hoá.
func (AccountRepository) FindIDByLogin(ctx context.Context, login string) (string, bool, error) {
	return findID(ctx, "tìm theo định danh", func(queries *db.Queries) (string, error) {
		return queries.FindAccountIDByLogin(ctx, &login)
	})
}

// FindIDByExternalLogin tìm tài khoản đã liên kết (provider, subject).
func (AccountRepository) FindIDByExternalLogin(ctx context.Context, provider, subject string) (string, bool, error) {
	return findID(ctx, "tìm theo liên kết", func(queries *db.Queries) (string, error) {
		return queries.FindAccountIDByExternalLogin(ctx, db.FindAccountIDByExternalLoginParams{Provider: provider, Subject: subject})
	})
}

// FindIDByEmailVerificationToken tìm theo bản băm token link xác minh email.
func (AccountRepository) FindIDByEmailVerificationToken(ctx context.Context, tokenHash []byte) (string, bool, error) {
	return findID(ctx, "tìm theo link xác minh", func(queries *db.Queries) (string, error) {
		return queries.FindAccountIDByEmailVerificationToken(ctx, tokenHash)
	})
}

// FindIDByPasswordResetToken tìm theo bản băm token link đặt lại mật khẩu.
func (AccountRepository) FindIDByPasswordResetToken(ctx context.Context, tokenHash []byte) (string, bool, error) {
	return findID(ctx, "tìm theo link đặt lại", func(queries *db.Queries) (string, error) {
		return queries.FindAccountIDByPasswordResetToken(ctx, tokenHash)
	})
}

// FindIDByExternalLinkToken tìm theo bản băm link token của yêu cầu liên kết.
func (AccountRepository) FindIDByExternalLinkToken(ctx context.Context, tokenHash []byte) (string, bool, error) {
	return findID(ctx, "tìm theo yêu cầu liên kết", func(queries *db.Queries) (string, error) {
		return queries.FindAccountIDByExternalLinkToken(ctx, tokenHash)
	})
}

// Add chèn tài khoản mới cùng các bảng con.
func (AccountRepository) Add(ctx context.Context, account *domain.Account) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	state := account.State()
	if err := queries.InsertAccount(ctx, db.InsertAccountParams{ID: state.ID, Kind: string(state.Kind), Email: nullable(state.Email),
		Username: nullable(state.Username), PasswordHash: nullable(state.PasswordHash), EmailVerifiedAt: nullableTime(state.EmailVerifiedAt),
		Locale: nullable(state.Locale), TimeZone: state.TimeZone, FullName: nullable(state.FullName), Phone: nullable(state.Phone)}); err != nil {
		return wrap("thêm tài khoản", err)
	}
	return saveParts(ctx, queries, account, state)
}

// Update lưu tài khoản khi version trong DB vẫn bằng account.Version() (tăng version); lệch → domain.ErrVersionConflict.
func (AccountRepository) Update(ctx context.Context, account *domain.Account) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	state := account.State()
	updated, err := queries.UpdateAccount(ctx, db.UpdateAccountParams{ID: state.ID, PasswordHash: nullable(state.PasswordHash),
		EmailVerifiedAt: nullableTime(state.EmailVerifiedAt), Locale: nullable(state.Locale), TimeZone: state.TimeZone, FullName: nullable(state.FullName),
		Phone: nullable(state.Phone), Version: state.Version})
	if err != nil {
		return wrap("cập nhật tài khoản", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return saveParts(ctx, queries, account, state)
}

// saveParts ghi các bảng con theo state và thay đổi phân công/liên kết của account.
func saveParts(ctx context.Context, queries *db.Queries, account *domain.Account, state domain.AccountState) error {
	id := state.ID
	var err error
	if mfa := state.MFA; mfa != nil {
		var lastUsedStep *int64
		if mfa.HasLastUsedStep {
			lastUsedStep = &mfa.LastUsedStep
		}
		err = queries.UpsertMFA(ctx, db.UpsertMFAParams{AccountID: id, SecretEnc: mfa.SecretEncrypted, ConfirmedAt: nullableTime(mfa.ConfirmedAt),
			LastUsedStep: lastUsedStep})
	} else {
		err = queries.DeleteMFA(ctx, id)
	}
	if err != nil {
		return wrap("ghi MFA", err)
	}
	if err := queries.DeleteRecoveryCodes(ctx, id); err != nil {
		return wrap("xoá mã khôi phục", err)
	}
	for _, code := range state.RecoveryCodes {
		if err := queries.InsertRecoveryCode(ctx, db.InsertRecoveryCodeParams{AccountID: id, CodeHash: code.Hash, UsedAt: nullableTime(code.UsedAt)}); err != nil {
			return wrap("ghi mã khôi phục", err)
		}
	}
	if verification := state.EmailVerification; verification != nil {
		err = queries.UpsertEmailVerification(ctx, db.UpsertEmailVerificationParams{AccountID: id, CodeHash: verification.CodeHash,
			TokenHash: verification.TokenHash, ExpiresAt: verification.ExpiresAt, FailedAttempts: verification.FailedAttempts})
	} else {
		err = queries.DeleteEmailVerification(ctx, id)
	}
	if err != nil {
		return wrap("ghi mã xác minh", err)
	}
	if reset := state.PasswordReset; reset != nil {
		err = queries.UpsertPasswordReset(ctx, db.UpsertPasswordResetParams{AccountID: id, TokenHash: reset.TokenHash, ExpiresAt: reset.ExpiresAt})
	} else {
		err = queries.DeletePasswordReset(ctx, id)
	}
	if err != nil {
		return wrap("ghi link đặt lại", err)
	}
	if request := state.ExternalLinkRequest; request != nil {
		err = queries.UpsertExternalLinkRequest(ctx, db.UpsertExternalLinkRequestParams{AccountID: id, Provider: request.Provider,
			Subject: request.Subject, TokenHash: request.TokenHash, CodeHash: request.CodeHash, ExpiresAt: request.ExpiresAt,
			FailedAttempts: request.FailedAttempts, CodesSent: request.CodesSent})
	} else {
		err = queries.DeleteExternalLinkRequest(ctx, id)
	}
	if err != nil {
		return wrap("ghi yêu cầu liên kết", err)
	}
	addedAssignments, removedAssignments := account.AssignmentChanges()
	for _, assignment := range removedAssignments {
		if err := queries.DeleteAssignment(ctx, db.DeleteAssignmentParams{AccountID: id, RoleID: assignment.RoleID, Scope: assignment.Scope}); err != nil {
			return wrap("xoá phân công", err)
		}
	}
	for _, assignment := range addedAssignments {
		if err := queries.InsertAssignment(ctx, db.InsertAssignmentParams{AccountID: id, RoleID: assignment.RoleID, Scope: assignment.Scope,
			GrantedBy: nullable(assignment.GrantedBy)}); err != nil {
			return wrap("thêm phân công", err)
		}
	}
	addedLogins, removedLogins := account.ExternalLoginChanges()
	for _, login := range removedLogins {
		if err := queries.DeleteExternalLogin(ctx, db.DeleteExternalLoginParams{Provider: login.Provider, Subject: login.Subject, AccountID: id}); err != nil {
			return wrap("gỡ liên kết", err)
		}
	}
	for _, login := range addedLogins {
		if err := queries.InsertExternalLogin(ctx, db.InsertExternalLoginParams{Provider: login.Provider, Subject: login.Subject, AccountID: id}); err != nil {
			return wrap("thêm liên kết", err)
		}
	}
	return nil
}

// LockGlobalOwners lấy pg_advisory_xact_lock của phân công owner phạm vi "*" rồi đếm.
func (AccountRepository) LockGlobalOwners(ctx context.Context) (int, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return 0, err
	}
	if err := queries.LockGlobalOwners(ctx); err != nil {
		return 0, wrap("khoá owner", err)
	}
	count, err := queries.CountGlobalOwners(ctx)
	return int(count), wrap("đếm owner", err)
}
