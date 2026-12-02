package domain

import (
	"fmt"

	"minibox/pkg/apperr"
)

// Mã lỗi ổn định của identity; mã không đổi giữa các phiên bản để BFF/frontend không phải đổi (ánh xạ thông báo theo Code).
var (
	// ErrLoginRequired: thiếu cả email lẫn username.
	ErrLoginRequired = apperr.New(apperr.Validation, "Identity.LoginRequired", "Cần email hoặc username.")
	// ErrInvalidEmail: email sai định dạng.
	ErrInvalidEmail = apperr.New(apperr.Validation, "Identity.InvalidEmail", "Email không hợp lệ.")
	// ErrInvalidUsername: username sai định dạng hoặc có dạng số điện thoại.
	ErrInvalidUsername = apperr.New(apperr.Validation, "Identity.InvalidUsername", "Username gồm 3–50 ký tự chữ, số, dấu chấm, gạch dưới, gạch ngang.")
	// ErrPasswordTooShort: mật khẩu ngắn hơn PasswordMinLength.
	ErrPasswordTooShort = apperr.New(apperr.Validation, "Identity.PasswordTooShort", fmt.Sprintf("Mật khẩu cần ít nhất %d ký tự.", PasswordMinLength))
	// ErrPasswordTooLong: mật khẩu dài hơn PasswordMaxLength.
	ErrPasswordTooLong = apperr.New(apperr.Validation, "Identity.PasswordTooLong", fmt.Sprintf("Mật khẩu tối đa %d ký tự.", PasswordMaxLength))
	// ErrPasswordTooCommon: mật khẩu nằm trong danh sách phổ biến.
	ErrPasswordTooCommon = apperr.New(apperr.Validation, "Identity.PasswordTooCommon", "Mật khẩu quá phổ biến, hãy chọn mật khẩu khác.")
	// ErrInvalidCredentials: sai mật khẩu hoặc tài khoản không tồn tại (cùng một lỗi để không lộ tài khoản).
	ErrInvalidCredentials = apperr.New(apperr.Failure, "Identity.InvalidCredentials", "Email/tên đăng nhập hoặc mật khẩu không đúng.")
	// ErrRegisterThrottled: đăng ký quá nhiều lần từ một IP.
	ErrRegisterThrottled = apperr.New(apperr.Failure, "Identity.RegisterThrottled", "Đăng ký quá nhiều lần, vui lòng thử lại sau.")
	// ErrInvalidEmailVerification: mã/link xác minh sai, hết hạn, đã huỷ hoặc không có (không lộ trạng thái).
	ErrInvalidEmailVerification = apperr.New(apperr.Validation, "Identity.InvalidEmailVerification", "Mã xác minh không đúng hoặc đã hết hạn, hãy yêu cầu gửi lại.")
	// ErrEmailVerificationUnavailable: tài khoản không có email hoặc email đã xác minh.
	ErrEmailVerificationUnavailable = apperr.New(apperr.Failure, "Identity.EmailVerificationUnavailable", "Tài khoản không có email cần xác minh.")
	// ErrEmailVerificationThrottled: gửi lại mã quá nhiều lần (theo email hoặc IP).
	ErrEmailVerificationThrottled = apperr.New(apperr.Failure, "Identity.EmailVerificationThrottled", "Gửi lại mã quá nhiều lần, vui lòng thử lại sau.")
	// ErrInvalidPasswordReset: link đặt lại sai, hết hạn, đã dùng hoặc đã bị thay.
	ErrInvalidPasswordReset = apperr.New(apperr.Validation, "Identity.InvalidPasswordReset", "Link đặt lại mật khẩu không hợp lệ hoặc đã hết hạn, hãy yêu cầu link mới.")
	// ErrPasswordResetThrottled: yêu cầu đặt lại quá nhiều lần (theo email hoặc IP).
	ErrPasswordResetThrottled = apperr.New(apperr.Failure, "Identity.PasswordResetThrottled", "Yêu cầu đặt lại mật khẩu quá nhiều lần, vui lòng thử lại sau.")
	// ErrPhoneLoginDisabled: đăng nhập bằng số điện thoại đang tắt (chờ OPEN-07).
	ErrPhoneLoginDisabled = apperr.New(apperr.Validation, "Identity.PhoneLoginDisabled", "Chưa hỗ trợ đăng nhập bằng số điện thoại, hãy dùng email hoặc tên đăng nhập.")
	// ErrLoginThrottled: định danh hoặc IP đang bị khoá tạm vì đăng nhập sai nhiều lần.
	ErrLoginThrottled = apperr.New(apperr.Failure, "Identity.LoginThrottled", "Đăng nhập sai nhiều lần, vui lòng thử lại sau ít phút.")
	// ErrMFAThrottled: nhập sai mã MFA nhiều lần (cùng mã lỗi với ErrLoginThrottled).
	ErrMFAThrottled = apperr.New(apperr.Failure, "Identity.LoginThrottled", "Nhập sai mã nhiều lần, vui lòng thử lại sau ít phút.")
	// ErrInvalidMFACode: mã TOTP/mã khôi phục sai, đã dùng hoặc sai định dạng.
	ErrInvalidMFACode = apperr.New(apperr.Failure, "Identity.InvalidMfaCode", "Mã xác thực không đúng hoặc đã được dùng.")
	// ErrMFANotEnrolled: tài khoản chưa có MFA đã xác nhận (hoặc chưa bắt đầu đăng ký).
	ErrMFANotEnrolled = apperr.New(apperr.Failure, "Identity.MfaNotEnrolled", "Tài khoản chưa bật xác thực hai lớp.")
	// ErrMFAAlreadyEnrolled: đăng ký lại trong khi MFA đã bật.
	ErrMFAAlreadyEnrolled = apperr.New(apperr.Failure, "Identity.MfaAlreadyEnrolled", "Tài khoản đã bật xác thực hai lớp.")
	// ErrMFARequiredForStaff: nhân viên tự tắt MFA (bắt buộc với nhân viên, spec §3.5).
	ErrMFARequiredForStaff = apperr.New(apperr.Forbidden, "Identity.MfaRequiredForStaff", "Nhân viên bắt buộc dùng xác thực hai lớp.")
	// ErrInvalidRefreshToken: refresh token không hợp lệ, hết hạn, đã thu hồi hoặc bị dùng lại (không phân biệt).
	ErrInvalidRefreshToken = apperr.New(apperr.Unauthorized, "Identity.InvalidRefreshToken", "Phiên đăng nhập không hợp lệ hoặc đã hết hạn.")
	// ErrRefreshTokenReused: refresh token đã xoay bị đưa lại; người gọi thu hồi cả phiên rồi trả ErrInvalidRefreshToken.
	ErrRefreshTokenReused = apperr.New(apperr.Unauthorized, "Identity.RefreshTokenReused", "Refresh token đã được dùng.")
	// ErrUnauthenticated: thao tác cần người gọi đã đăng nhập (sub là id tài khoản còn tồn tại).
	ErrUnauthenticated = apperr.New(apperr.Unauthorized, "Identity.Unauthenticated", "Cần đăng nhập.")
	// ErrSocialProviderUnavailable: provider không hỗ trợ hoặc chưa bật ở môi trường này.
	ErrSocialProviderUnavailable = apperr.New(apperr.NotFound, "Identity.SocialProviderUnavailable", "Phương thức đăng nhập này chưa được bật.")
	// ErrSocialLoginFailed: provider từ chối code hoặc không gọi được provider.
	ErrSocialLoginFailed = apperr.New(apperr.Unauthorized, "Identity.SocialLoginFailed", "Đăng nhập qua tài khoản liên kết không thành công, hãy thử lại.")
	// ErrSocialEmailUnverified: provider không trả email đã xác minh.
	ErrSocialEmailUnverified = apperr.New(apperr.Validation, "Identity.SocialEmailUnverified", "Tài khoản liên kết chưa có email đã xác minh.")
	// ErrSocialEmailTaken: email provider trả về đã thuộc tài khoản có sẵn; không tự gộp (spec §3.3). Bản trả cho client mang
	// link token ở Details[0] (xem SocialEmailTaken).
	ErrSocialEmailTaken = apperr.New(apperr.Conflict, "Identity.SocialEmailTaken", "Email này đã có tài khoản; hãy đăng nhập tài khoản đó hoặc nhập mã gửi qua email để liên kết.")
	// ErrInvalidSocialLink: link token sai, hết hạn, thuộc tài khoản khác, hoặc mã email sai.
	ErrInvalidSocialLink = apperr.New(apperr.Validation, "Identity.InvalidSocialLink", "Yêu cầu liên kết không hợp lệ hoặc đã hết hạn, hoặc mã không đúng.")
	// ErrSocialLinkCodeThrottled: đã gửi đủ số mã cho yêu cầu liên kết.
	ErrSocialLinkCodeThrottled = apperr.New(apperr.Failure, "Identity.SocialLinkCodeThrottled", "Đã gửi mã quá nhiều lần; hãy đăng nhập Google/Facebook lại để bắt đầu lại.")
	// ErrReauthenticationRequired: cần phiên vừa xác thực (5 phút, kèm MFA nếu đã bật); cùng mã với step-up của authz.
	ErrReauthenticationRequired = apperr.New(apperr.StepUpRequired, "step_up_required", "Cần xác thực lại.")
	// ErrExternalLoginNotFound: tài khoản chưa liên kết provider này.
	ErrExternalLoginNotFound = apperr.New(apperr.NotFound, "Identity.ExternalLoginNotFound", "Tài khoản chưa liên kết phương thức này.")
	// ErrLastLoginMethod: gỡ liên kết sẽ làm tài khoản không còn cách đăng nhập nào.
	ErrLastLoginMethod = apperr.New(apperr.Conflict, "Identity.LastLoginMethod", "Không thể gỡ cách đăng nhập cuối cùng; hãy đặt mật khẩu hoặc liên kết cách khác trước.")
	// ErrAssignmentNotFound: tài khoản, vai trò hoặc phân công cần thu hồi không tồn tại.
	ErrAssignmentNotFound = apperr.New(apperr.NotFound, "Identity.AssignmentNotFound", "Không tìm thấy tài khoản, vai trò hoặc phân công.")
	// ErrAssignmentInvalidScope: phạm vi phân công sai dạng.
	ErrAssignmentInvalidScope = apperr.New(apperr.Validation, "Identity.AssignmentInvalid", "Phạm vi phải là *, wh:<id> hoặc farm:<id>.")
	// ErrAssignmentKindMismatch: vai trò không áp dụng cho loại tài khoản.
	ErrAssignmentKindMismatch = apperr.New(apperr.Validation, "Identity.AssignmentInvalid", "Vai trò không áp dụng cho loại tài khoản này.")
	// ErrAssignmentForbidden: người gọi thiếu quyền trong phạm vi hoặc tự đổi phân công của mình (không lộ lý do cụ thể).
	ErrAssignmentForbidden = apperr.New(apperr.Forbidden, "Auth.Forbidden", "Không có quyền thực hiện thao tác.")
	// ErrLastOwner: thu hồi phân công owner phạm vi * cuối cùng sẽ khoá hệ thống (không còn ai quản trị được).
	ErrLastOwner = apperr.New(apperr.Conflict, "Identity.LastOwner", "Phải còn ít nhất một chủ shop toàn quyền.")
	// ErrInvalidLocale: locale không đúng dạng BCP 47.
	ErrInvalidLocale = apperr.New(apperr.Validation, "Identity.InvalidLocale", "Mã ngôn ngữ không hợp lệ.")
	// ErrInvalidTimeZone: múi giờ không phải mã IANA có thật.
	ErrInvalidTimeZone = apperr.New(apperr.Validation, "Identity.InvalidTimeZone", "Múi giờ không hợp lệ.")
	// ErrInvalidFullName: họ tên rỗng sau khi cắt khoảng trắng, dài quá FullNameMaxLength hoặc có ký tự điều khiển.
	ErrInvalidFullName = apperr.New(apperr.Validation, "Identity.InvalidFullName", fmt.Sprintf("Họ tên gồm 1–%d ký tự.", FullNameMaxLength))
	// ErrInvalidPhone: số điện thoại không phải 8–15 chữ số (cho phép + đầu, khoảng trắng, dấu chấm, gạch ngang).
	ErrInvalidPhone = apperr.New(apperr.Validation, "Identity.InvalidPhone", "Số điện thoại không hợp lệ.")
	// ErrInvalidAddress: thiếu trường địa chỉ, quá dài hoặc có ký tự điều khiển.
	ErrInvalidAddress = apperr.New(apperr.Validation, "Identity.InvalidAddress", "Địa chỉ cần đủ người nhận, số nhà/đường, phường/xã và tỉnh/thành.")
	// ErrAddressNotFound: địa chỉ không có hoặc thuộc tài khoản khác (không phân biệt để không lộ địa chỉ của người khác).
	ErrAddressNotFound = apperr.New(apperr.NotFound, "Identity.AddressNotFound", "Không tìm thấy địa chỉ.")
	// ErrAddressLimitReached: sổ địa chỉ đã đủ MaxAddressesPerAccount.
	ErrAddressLimitReached = apperr.New(apperr.Conflict, "Identity.AddressLimitReached", fmt.Sprintf("Sổ địa chỉ tối đa %d địa chỉ.", MaxAddressesPerAccount))
	// ErrInvalidCurrentPassword: mật khẩu hiện tại sai, hoặc tài khoản chưa có mật khẩu (đặt qua quên mật khẩu).
	ErrInvalidCurrentPassword = apperr.New(apperr.Validation, "Identity.InvalidCurrentPassword", "Mật khẩu hiện tại không đúng.")
	// ErrPasswordChangeThrottled: nhập sai mật khẩu hiện tại nhiều lần (cùng mã lỗi với ErrLoginThrottled).
	ErrPasswordChangeThrottled = apperr.New(apperr.Failure, "Identity.LoginThrottled", "Nhập sai mật khẩu nhiều lần, vui lòng thử lại sau ít phút.")
	// ErrVersionConflict: bản ghi đã bị lệnh khác sửa giữa lúc tải và lúc lưu.
	ErrVersionConflict = apperr.New(apperr.Conflict, "Identity.VersionConflict", "Dữ liệu đã thay đổi, hãy thử lại.")
)

// SocialEmailTaken trả bản sao ErrSocialEmailTaken mang linkToken ở Details[0] để BFF giữ cho bước xác minh liên kết.
func SocialEmailTaken(linkToken string) *apperr.Error {
	problem := *ErrSocialEmailTaken
	problem.Details = []string{linkToken}
	return &problem
}
