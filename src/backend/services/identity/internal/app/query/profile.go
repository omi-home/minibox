package query

import (
	"context"

	"github.com/google/uuid"

	"minibox/pkg/currentuser"
	"minibox/services/identity/internal/domain"
)

// ProfileDTO là hồ sơ của tài khoản; chuỗi rỗng = chưa có.
type ProfileDTO struct {
	Kind, Email, Username string
	EmailVerified         bool
	FullName, Phone       string
}

// AddressDTO là một địa chỉ trong sổ địa chỉ.
type AddressDTO struct {
	ID        string
	Fields    domain.AddressFields
	IsDefault bool
}

// ProfileReader đọc hồ sơ và sổ địa chỉ cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction.
type ProfileReader interface {
	// GetProfile trả found = false nếu tài khoản không tồn tại.
	GetProfile(ctx context.Context, accountID string) (profile ProfileDTO, found bool, err error)
	// ListAddresses trả sổ địa chỉ của tài khoản: mặc định trước, rồi theo thứ tự thêm.
	ListAddresses(ctx context.Context, accountID string) ([]AddressDTO, error)
}

// GetMyProfile đọc hồ sơ của người đang đăng nhập.
type GetMyProfile struct {
	reader ProfileReader
}

// NewGetMyProfile ghép handler từ port đọc (gọi ở cmd/identity).
func NewGetMyProfile(reader ProfileReader) *GetMyProfile { return &GetMyProfile{reader: reader} }

// Handle trả hồ sơ của người gọi (theo sub). Lỗi domain.ErrUnauthenticated khi ẩn danh hoặc tài khoản không còn.
func (handler *GetMyProfile) Handle(ctx context.Context) (ProfileDTO, error) {
	accountID, err := callerID(ctx)
	if err != nil {
		return ProfileDTO{}, err
	}
	profile, found, err := handler.reader.GetProfile(ctx, accountID)
	if err != nil {
		return ProfileDTO{}, err
	}
	if !found {
		return ProfileDTO{}, domain.ErrUnauthenticated
	}
	return profile, nil
}

// ListMyAddresses đọc sổ địa chỉ của người đang đăng nhập (chỉ của mình).
type ListMyAddresses struct {
	reader ProfileReader
}

// NewListMyAddresses ghép handler từ port đọc (gọi ở cmd/identity).
func NewListMyAddresses(reader ProfileReader) *ListMyAddresses {
	return &ListMyAddresses{reader: reader}
}

// Handle trả sổ địa chỉ của người gọi. Lỗi domain.ErrUnauthenticated khi ẩn danh.
func (handler *ListMyAddresses) Handle(ctx context.Context) ([]AddressDTO, error) {
	accountID, err := callerID(ctx)
	if err != nil {
		return nil, err
	}
	return handler.reader.ListAddresses(ctx, accountID)
}

// callerID trả id tài khoản của người gọi; ẩn danh hoặc sub không phải UUID → domain.ErrUnauthenticated.
func callerID(ctx context.Context) (string, error) {
	user, ok := currentuser.From(ctx)
	if !ok {
		return "", domain.ErrUnauthenticated
	}
	if _, err := uuid.Parse(user.ID); err != nil {
		return "", domain.ErrUnauthenticated
	}
	return user.ID, nil
}
