package command

import (
	"context"

	"github.com/google/uuid"

	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/domain"
)

// UpdateProfileInput là họ tên và số điện thoại liên hệ mới (rỗng = xoá).
type UpdateProfileInput struct {
	FullName, Phone string
}

// UpdateProfile đổi hồ sơ của người đang đăng nhập (tài khoản lấy từ sub, không từ body).
type UpdateProfile struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
}

// NewUpdateProfile ghép handler từ các port (gọi ở cmd/identity).
func NewUpdateProfile(unitOfWork app.UnitOfWork, accounts app.AccountRepository) *UpdateProfile {
	return &UpdateProfile{unitOfWork: unitOfWork, accounts: accounts}
}

// Handle đổi hồ sơ, ghi audit AccountProfileChanged khi có thay đổi; ghi đè theo lần gửi sau cùng (dữ liệu của chính mình).
// Lỗi domain.ErrUnauthenticated, domain.ErrInvalidFullName, domain.ErrInvalidPhone.
func (handler *UpdateProfile) Handle(ctx context.Context, input UpdateProfileInput) error {
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, _, err := lockCallerAccount(ctx, handler.accounts)
		if err != nil {
			return err
		}
		if err := account.ChangeProfile(input.FullName, input.Phone); err != nil {
			return err
		}
		return saveAccount(ctx, handler.accounts, account)
	})
}

// AddressInput là nội dung địa chỉ gửi lên; IsDefault = true đặt làm mặc định (bỏ mặc định cũ).
type AddressInput struct {
	Fields    domain.AddressFields
	IsDefault bool
}

// AddressBook gom các lệnh sổ địa chỉ của người đang đăng nhập. Mỗi lệnh khoá tài khoản người gọi trước (tuần tự thao tác trên
// một sổ địa chỉ để đếm giới hạn và cờ mặc định không bị chồng).
type AddressBook struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	addresses  app.AddressRepository
}

// NewAddressBook ghép handler từ các port (gọi ở cmd/identity).
func NewAddressBook(unitOfWork app.UnitOfWork, accounts app.AccountRepository, addresses app.AddressRepository) *AddressBook {
	return &AddressBook{unitOfWork: unitOfWork, accounts: accounts, addresses: addresses}
}

// Add thêm địa chỉ vào sổ của người gọi, trả địa chỉ đã chuẩn hoá. Địa chỉ đầu tiên luôn là mặc định. Lỗi domain.ErrUnauthenticated,
// domain.ErrInvalidAddress, domain.ErrInvalidPhone, domain.ErrAddressLimitReached.
func (book *AddressBook) Add(ctx context.Context, input AddressInput) (domain.AddressState, error) {
	id, err := newID()
	if err != nil {
		return domain.AddressState{}, err
	}
	var added domain.AddressState
	err = book.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, _, err := lockCallerAccount(ctx, book.accounts)
		if err != nil {
			return err
		}
		count, err := book.addresses.Count(ctx, account.ID())
		if err != nil {
			return err
		}
		if count >= domain.MaxAddressesPerAccount {
			return domain.ErrAddressLimitReached
		}
		address, err := domain.NewAddress(id, account.ID(), input.Fields, input.IsDefault, count == 0)
		if err != nil {
			return err
		}
		if address.IsDefault() {
			if err := book.addresses.ClearDefault(ctx, account.ID(), id); err != nil {
				return err
			}
		}
		if err := book.addresses.Add(ctx, address); err != nil {
			return err
		}
		added = address.State()
		return writeEvents(ctx, address.PullEvents())
	})
	return added, err
}

// Change sửa địa chỉ addressID của người gọi. Lỗi domain.ErrUnauthenticated, domain.ErrAddressNotFound (không có hoặc của
// người khác), domain.ErrInvalidAddress, domain.ErrInvalidPhone.
func (book *AddressBook) Change(ctx context.Context, addressID string, input AddressInput) error {
	return book.withOwnAddress(ctx, addressID, func(ctx context.Context, address *domain.Address) error {
		if err := address.Change(input.Fields, input.IsDefault); err != nil {
			return err
		}
		if address.IsDefault() {
			if err := book.addresses.ClearDefault(ctx, address.AccountID(), address.ID()); err != nil {
				return err
			}
		}
		if err := book.addresses.Update(ctx, address); err != nil {
			return err
		}
		return writeEvents(ctx, address.PullEvents())
	})
}

// Remove xoá địa chỉ addressID của người gọi (xoá địa chỉ mặc định thì sổ không còn mặc định). Lỗi domain.ErrUnauthenticated,
// domain.ErrAddressNotFound.
func (book *AddressBook) Remove(ctx context.Context, addressID string) error {
	return book.withOwnAddress(ctx, addressID, func(ctx context.Context, address *domain.Address) error {
		address.Remove()
		if err := book.addresses.Remove(ctx, address); err != nil {
			return err
		}
		return writeEvents(ctx, address.PullEvents())
	})
}

// withOwnAddress khoá tài khoản người gọi rồi địa chỉ, chạy work khi địa chỉ thuộc người gọi; phạm vi lấy từ bản ghi đã tải.
func (book *AddressBook) withOwnAddress(ctx context.Context, addressID string, work func(ctx context.Context, address *domain.Address) error) error {
	if _, err := uuid.Parse(addressID); err != nil {
		return domain.ErrAddressNotFound
	}
	return book.unitOfWork.Do(ctx, func(ctx context.Context) error {
		account, _, err := lockCallerAccount(ctx, book.accounts)
		if err != nil {
			return err
		}
		address, found, err := book.addresses.GetForUpdate(ctx, addressID)
		if err != nil {
			return err
		}
		if !found || address.AccountID() != account.ID() {
			return domain.ErrAddressNotFound
		}
		return work(ctx, address)
	})
}

// ChangePasswordInput là mật khẩu hiện tại, mật khẩu mới và refresh token của phiên đang dùng (phiên được giữ lại).
type ChangePasswordInput struct {
	CurrentPassword, NewPassword, RefreshToken string
}

// Validate kiểm có mật khẩu hiện tại (không quá dài) và refresh token đúng dạng. Trả lỗi ValidationFailedCode.
func (input ChangePasswordInput) Validate() error {
	if input.CurrentPassword == "" || tooLong(input.CurrentPassword, domain.PasswordMaxLength) {
		return invalid("Cần mật khẩu hiện tại.")
	}
	if !domain.ValidRefreshTokenInput(input.RefreshToken) {
		return invalid("Refresh token không hợp lệ.")
	}
	return nil
}

// ChangePassword đổi mật khẩu của người đang đăng nhập.
type ChangePassword struct {
	unitOfWork app.UnitOfWork
	accounts   app.AccountRepository
	throttles  app.LoginThrottleRepository
	tokens     app.RefreshTokenRepository
	hasher     app.PasswordHasher
	now        app.Clock
}

// NewChangePassword ghép handler từ các port (gọi ở cmd/identity).
func NewChangePassword(unitOfWork app.UnitOfWork, accounts app.AccountRepository, throttles app.LoginThrottleRepository,
	tokens app.RefreshTokenRepository, hasher app.PasswordHasher, now app.Clock) *ChangePassword {
	return &ChangePassword{unitOfWork: unitOfWork, accounts: accounts, throttles: throttles, tokens: tokens, hasher: hasher, now: now}
}

// Handle kiểm mật khẩu hiện tại, thay mật khẩu, thu hồi mọi phiên khác (giữ phiên của RefreshToken) và ghi audit PasswordChanged.
// Lần sai được đếm (cả khi trả lỗi) theo tài khoản; đủ domain.AccountThreshold thì khoá tạm.
// Lỗi: domain.ErrUnauthenticated; domain.ErrInvalidRefreshToken khi refresh token không phải phiên còn sống của người gọi;
// domain.ErrPasswordChangeThrottled; domain.ErrInvalidCurrentPassword (kể cả tài khoản chưa có mật khẩu); lỗi mật khẩu yếu.
func (handler *ChangePassword) Handle(ctx context.Context, input ChangePasswordInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := domain.ValidatePassword(input.NewPassword); err != nil {
		return err
	}
	accountID, _, err := callerAccountID(ctx)
	if err != nil {
		return err
	}
	return runKeepingFailure(ctx, handler.unitOfWork, func(ctx context.Context) (error, error) {
		now := handler.now()
		throttle, err := handler.throttles.Lock(ctx, domain.PasswordChangeThrottleKey(accountID))
		if err != nil {
			return nil, err
		}
		if throttle.IsLocked(now) {
			return domain.ErrPasswordChangeThrottled, nil
		}
		account, _, err := lockCallerAccount(ctx, handler.accounts)
		if err != nil {
			return nil, err
		}
		session, found, err := handler.tokens.GetForUpdate(ctx, domain.HashRefreshToken(input.RefreshToken))
		if err != nil {
			return nil, err
		}
		if !found || session.Revoked() || session.AccountID() != account.ID() {
			return domain.ErrInvalidRefreshToken, nil
		}
		if !account.HasPassword() || handler.hasher.Verify(account.PasswordHash(), input.CurrentPassword) == app.PasswordFailed {
			if err := recordFailure(ctx, handler.throttles, throttle, domain.AccountThreshold, now); err != nil {
				return nil, err
			}
			return domain.ErrInvalidCurrentPassword, nil
		}
		if err := resetThrottle(ctx, handler.throttles, throttle); err != nil {
			return nil, err
		}
		hash, err := handler.hasher.Hash(input.NewPassword)
		if err != nil {
			return nil, err
		}
		account.ChangePassword(hash)
		if err := saveAccount(ctx, handler.accounts, account); err != nil {
			return nil, err
		}
		return nil, handler.tokens.RevokeOtherSessions(ctx, account.ID(), session.FamilyID(), now)
	})
}
