package store

import (
	"context"

	"minibox/services/identity/internal/domain"
	"minibox/services/identity/internal/store/db"
)

// AddressRepository cài app.AddressRepository bằng sqlc trên transaction của uow.Do. Không giữ trạng thái.
type AddressRepository struct{}

// GetForUpdate tải địa chỉ bằng SELECT … FOR UPDATE.
func (AddressRepository) GetForUpdate(ctx context.Context, id string) (*domain.Address, bool, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return nil, false, err
	}
	row, err := queries.GetAddressForUpdate(ctx, id)
	if ok, err := found(err); !ok {
		return nil, false, wrap("tải địa chỉ", err)
	}
	return domain.RestoreAddress(domain.AddressState{ID: row.ID, AccountID: row.AccountID, IsDefault: row.IsDefault, Version: row.Version,
		Fields: domain.AddressFields{RecipientName: row.RecipientName, Phone: row.Phone, Line: row.Line, Ward: row.Ward, Province: row.Province}}), true, nil
}

// Count đếm địa chỉ của tài khoản.
func (AddressRepository) Count(ctx context.Context, accountID string) (int, error) {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return 0, err
	}
	count, err := queries.CountAddresses(ctx, accountID)
	return int(count), wrap("đếm địa chỉ", err)
}

// ClearDefault bỏ cờ mặc định của các địa chỉ khác keepID.
func (AddressRepository) ClearDefault(ctx context.Context, accountID, keepID string) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	return wrap("bỏ địa chỉ mặc định", queries.ClearDefaultAddress(ctx, db.ClearDefaultAddressParams{AccountID: accountID, ID: keepID}))
}

// Add chèn địa chỉ mới.
func (AddressRepository) Add(ctx context.Context, address *domain.Address) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	state := address.State()
	fields := state.Fields
	return wrap("thêm địa chỉ", queries.InsertAddress(ctx, db.InsertAddressParams{ID: state.ID, AccountID: state.AccountID,
		RecipientName: fields.RecipientName, Phone: fields.Phone, Line: fields.Line, Ward: fields.Ward, Province: fields.Province,
		IsDefault: state.IsDefault}))
}

// Update lưu địa chỉ khi version trong DB vẫn bằng address.Version() (tăng version); lệch → domain.ErrVersionConflict.
func (AddressRepository) Update(ctx context.Context, address *domain.Address) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	state := address.State()
	fields := state.Fields
	updated, err := queries.UpdateAddress(ctx, db.UpdateAddressParams{ID: state.ID, RecipientName: fields.RecipientName, Phone: fields.Phone,
		Line: fields.Line, Ward: fields.Ward, Province: fields.Province, IsDefault: state.IsDefault, Version: state.Version})
	if err != nil {
		return wrap("cập nhật địa chỉ", err)
	}
	if updated == 0 {
		return domain.ErrVersionConflict
	}
	return nil
}

// Remove xoá địa chỉ.
func (AddressRepository) Remove(ctx context.Context, address *domain.Address) error {
	queries, err := queriesInTransaction(ctx)
	if err != nil {
		return err
	}
	return wrap("xoá địa chỉ", queries.DeleteAddress(ctx, address.ID()))
}
