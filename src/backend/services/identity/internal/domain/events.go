package domain

// Event là thay đổi nghiệp vụ aggregate vừa ghi nhận; tầng app ghi mỗi event một dòng audit_log (và sự kiện tích hợp nếu cần)
// trong cùng transaction. Payload là struct có thẻ json chỉ chứa trường cần cho truy vết: không mật khẩu, token, mã, email,
// username hay subject phía provider (PII), để audit_log không phải che lại (finding 595.24, 173.23).
type Event struct {
	// Action là tên sự kiện, vd. "AccountRegistered".
	Action string
	// AggregateType và AggregateID chỉ đối tượng bị tác động.
	AggregateType string
	AggregateID   string
	// Payload được lưu dạng JSON.
	Payload any
}

// Tên sự kiện của Account.
const (
	ActionAccountRegistered         = "AccountRegistered"
	ActionEmailVerified             = "EmailVerified"
	ActionPasswordResetCompleted    = "PasswordResetCompleted"
	ActionLoginFailed               = "LoginFailed"
	ActionMFAEnabled                = "MfaEnabled"
	ActionMFADisabled               = "MfaDisabled"
	ActionSessionRevoked            = "SessionRevoked"
	ActionAccountPreferencesChanged = "AccountPreferencesChanged"
	ActionRoleAssignmentGranted     = "RoleAssignmentGranted"
	ActionRoleAssignmentRevoked     = "RoleAssignmentRevoked"
	ActionExternalLoginLinked       = "ExternalLoginLinked"
	ActionExternalLoginUnlinked     = "ExternalLoginUnlinked"
	ActionAccountProfileChanged     = "AccountProfileChanged"
	ActionPasswordChanged           = "PasswordChanged"
)

// Tên sự kiện của Address.
const (
	ActionAddressAdded   = "AddressAdded"
	ActionAddressChanged = "AddressChanged"
	ActionAddressRemoved = "AddressRemoved"
)

// AddressAggregateType là AggregateType của mọi event của Address.
const AddressAggregateType = "Address"

// AddressEventPayload là payload của event Address: chỉ id (họ tên, số điện thoại, địa chỉ là PII, không ghi vào audit).
type AddressEventPayload struct {
	AccountID string `json:"accountId"`
	AddressID string `json:"addressId"`
	IsDefault bool   `json:"isDefault"`
}

// AccountAggregateType là AggregateType của mọi event của Account.
const AccountAggregateType = "Account"

// AccountEventPayload là payload của event chỉ cần id tài khoản (đăng ký, xác minh email, MFA…).
type AccountEventPayload struct {
	AccountID string `json:"accountId"`
	Kind      Kind   `json:"kind,omitempty"`
}

// SessionRevokedPayload là payload của SessionRevoked; Reason là "logout", "reuse" (token đã xoay bị đưa lại) hoặc "mfa".
type SessionRevokedPayload struct {
	AccountID string `json:"accountId"`
	FamilyID  string `json:"familyId"`
	Reason    string `json:"reason"`
}

// PreferencesChangedPayload là payload của AccountPreferencesChanged; Locale rỗng = bỏ chọn.
type PreferencesChangedPayload struct {
	AccountID string `json:"accountId"`
	Locale    string `json:"locale,omitempty"`
	TimeZone  string `json:"timeZone"`
}

// AssignmentItem là một dòng của ảnh chụp phân công (mã vai trò, phạm vi).
type AssignmentItem struct {
	Role  string `json:"role"`
	Scope string `json:"scope"`
}

// AssignmentChangedPayload là payload của RoleAssignmentGranted/Revoked: phân công trước và sau thay đổi (spec §3.6).
type AssignmentChangedPayload struct {
	Role   string           `json:"role"`
	Scope  string           `json:"scope"`
	Before []AssignmentItem `json:"before"`
	After  []AssignmentItem `json:"after"`
}

// ExternalLoginPayload là payload của ExternalLoginLinked/Unlinked; không mang subject phía provider.
type ExternalLoginPayload struct {
	AccountID string `json:"accountId"`
	Provider  string `json:"provider"`
}
