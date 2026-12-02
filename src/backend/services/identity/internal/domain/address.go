package domain

import "strings"

// AddressFields là nội dung một địa chỉ nhận hàng theo đơn vị hành chính hai cấp: người nhận, số điện thoại, số nhà/đường,
// phường/xã, tỉnh/thành.
type AddressFields struct {
	RecipientName, Phone, Line, Ward, Province string
}

// normalize cắt khoảng trắng mọi trường, chuẩn hoá số điện thoại. Lỗi ErrInvalidAddress, ErrInvalidPhone.
func (fields AddressFields) normalize() (AddressFields, error) {
	fields = AddressFields{RecipientName: strings.TrimSpace(fields.RecipientName), Phone: strings.TrimSpace(fields.Phone),
		Line: strings.TrimSpace(fields.Line), Ward: strings.TrimSpace(fields.Ward), Province: strings.TrimSpace(fields.Province)}
	if !validText(fields.RecipientName, FullNameMaxLength) || !validText(fields.Line, AddressLineMaxLength) ||
		!validText(fields.Ward, AdministrativeUnitMaxLength) || !validText(fields.Province, AdministrativeUnitMaxLength) {
		return AddressFields{}, ErrInvalidAddress
	}
	phone, ok := NormalizePhone(fields.Phone)
	if !ok {
		return AddressFields{}, ErrInvalidPhone
	}
	fields.Phone = phone
	return fields, nil
}

// AddressState là trạng thái lưu trữ của Address (tầng store đọc/ghi).
type AddressState struct {
	ID, AccountID string
	Fields        AddressFields
	IsDefault     bool
	Version       int64
}

// Address là một địa chỉ trong sổ địa chỉ của tài khoản. Chỉ chủ tài khoản đọc/sửa (tầng app so AccountID với người gọi);
// tối đa một địa chỉ mặc định mỗi tài khoản (tầng app bỏ mặc định cũ khi IsDefault, DB chặn thêm bằng index unique).
type Address struct {
	state  AddressState
	events []Event
}

// NewAddress tạo địa chỉ mới của accountID; first = sổ địa chỉ đang trống (địa chỉ đầu tiên luôn là mặc định). Ghi AddressAdded.
// Lỗi ErrInvalidAddress, ErrInvalidPhone.
func NewAddress(id, accountID string, fields AddressFields, isDefault, first bool) (*Address, error) {
	fields, err := fields.normalize()
	if err != nil {
		return nil, err
	}
	address := &Address{state: AddressState{ID: id, AccountID: accountID, Fields: fields, IsDefault: isDefault || first}}
	address.raise(ActionAddressAdded)
	return address, nil
}

// RestoreAddress dựng lại Address từ trạng thái đã lưu (chỉ tầng store gọi).
func RestoreAddress(state AddressState) *Address { return &Address{state: state} }

// State trả bản sao trạng thái để lưu.
func (address *Address) State() AddressState { return address.state }

// ID trả id địa chỉ.
func (address *Address) ID() string { return address.state.ID }

// AccountID trả id tài khoản sở hữu.
func (address *Address) AccountID() string { return address.state.AccountID }

// IsDefault cho biết đây là địa chỉ mặc định.
func (address *Address) IsDefault() bool { return address.state.IsDefault }

// Version trả version đã tải (Update so khớp để chặn ghi đè).
func (address *Address) Version() int64 { return address.state.Version }

// Change sửa nội dung và cờ mặc định; ghi AddressChanged khi có thay đổi. Lỗi ErrInvalidAddress, ErrInvalidPhone.
func (address *Address) Change(fields AddressFields, isDefault bool) error {
	fields, err := fields.normalize()
	if err != nil {
		return err
	}
	if fields == address.state.Fields && isDefault == address.state.IsDefault {
		return nil
	}
	address.state.Fields, address.state.IsDefault = fields, isDefault
	address.raise(ActionAddressChanged)
	return nil
}

// Remove ghi AddressRemoved; tầng app xoá dòng sau đó.
func (address *Address) Remove() { address.raise(ActionAddressRemoved) }

// PullEvents trả và xoá các event đã ghi.
func (address *Address) PullEvents() []Event {
	events := address.events
	address.events = nil
	return events
}

func (address *Address) raise(action string) {
	address.events = append(address.events, Event{Action: action, AggregateType: AddressAggregateType, AggregateID: address.state.ID,
		Payload: AddressEventPayload{AccountID: address.state.AccountID, AddressID: address.state.ID, IsDefault: address.state.IsDefault}})
}
