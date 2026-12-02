package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"strings"
	"time"
)

// Ngưỡng và thời gian khoá của LoginThrottle (spec §3.1).
const (
	// AccountThreshold là số lần sai liên tiếp của một định danh (hoặc mã MFA của một tài khoản) trước khi khoá.
	AccountThreshold = 5
	// IPThreshold là số lần sai từ một IP (mọi định danh) trước khi khoá IP.
	IPThreshold = 20
	// RegisterIPThreshold là số lượt đăng ký/gửi email mỗi IP trong ThrottleWindow trước khi khoá tạm.
	// ponytail: đếm theo IP nên NAT dùng chung bị chặn sớm; nâng ngưỡng hoặc thêm CAPTCHA ở BFF nếu gặp thật.
	RegisterIPThreshold = 10
	// EmailThreshold là số lần gửi lại mã xác minh / yêu cầu đặt lại mật khẩu mỗi email trong ThrottleWindow.
	EmailThreshold = 5
	// BaseLock là thời gian khoá lần đầu; MaxLock là trần; ThrottleWindow: không sai thêm trong khoảng này thì bộ đếm về 0.
	BaseLock       = time.Minute
	MaxLock        = 30 * time.Minute
	ThrottleWindow = time.Hour
	// IdentifierMaxLength chặn định danh đăng nhập/email cực dài trước khi băm khoá đếm (RFC 5321: email tối đa 254).
	IdentifierMaxLength = 254
)

// LoginThrottle là bộ đếm nhập sai của một khoá (định danh, IP, email, MFA của tài khoản): tới ngưỡng thì khoá tạm, mỗi lần sai
// thêm khoá gấp đôi tới MaxLock; quên sau ThrottleWindow không sai. Repository nạp kèm khoá advisory theo key để hai lần sai song
// song đếm tuần tự (finding 173.58, 173.62).
// ponytail: khoá theo định danh cho phép kẻ khác cố tình khoá tạm tài khoản nạn nhân (tối đa 30 phút mỗi lần); nếu bị lạm dụng
// thì thêm CAPTCHA/thiết bị tin cậy thay vì nới ngưỡng.
type LoginThrottle struct {
	key           string
	failures      int32
	lastFailureAt time.Time
	lockedUntil   time.Time
	stored        bool
}

// NewLoginThrottle tạo bộ đếm rỗng chưa lưu cho key.
func NewLoginThrottle(key string) *LoginThrottle { return &LoginThrottle{key: key} }

// RestoreLoginThrottle dựng lại bộ đếm đã lưu (lockedUntil zero = không khoá); chỉ repository dùng.
func RestoreLoginThrottle(key string, failures int32, lastFailureAt, lockedUntil time.Time) *LoginThrottle {
	return &LoginThrottle{key: key, failures: failures, lastFailureAt: lastFailureAt, lockedUntil: lockedUntil, stored: true}
}

// Key trả khoá đếm.
func (throttle *LoginThrottle) Key() string { return throttle.key }

// Failures trả số lần sai trong cửa sổ hiện tại.
func (throttle *LoginThrottle) Failures() int32 { return throttle.failures }

// LastFailureAt trả lần sai gần nhất.
func (throttle *LoginThrottle) LastFailureAt() time.Time { return throttle.lastFailureAt }

// LockedUntil trả hạn khoá; zero là không khoá.
func (throttle *LoginThrottle) LockedUntil() time.Time { return throttle.lockedUntil }

// Stored cho biết bộ đếm đã có dòng trong DB (Reset bộ đếm chưa lưu thì không cần ghi).
func (throttle *LoginThrottle) Stored() bool { return throttle.stored }

// IsLocked cho biết còn trong thời gian khoá tại now.
func (throttle *LoginThrottle) IsLocked(now time.Time) bool { return throttle.lockedUntil.After(now) }

// RecordFailure ghi một lần sai: đếm lại từ 1 nếu lần sai trước đã quá ThrottleWindow, tới threshold thì khoá LockFor.
func (throttle *LoginThrottle) RecordFailure(threshold int32, now time.Time) {
	if throttle.lastFailureAt.Before(now.Add(-ThrottleWindow)) {
		throttle.failures = 1
	} else {
		throttle.failures++
	}
	throttle.lastFailureAt = now
	if lockFor, locked := LockFor(throttle.failures, threshold); locked {
		throttle.lockedUntil = now.Add(lockFor)
	}
}

// Reset xoá bộ đếm sau khi nhập đúng.
func (throttle *LoginThrottle) Reset() {
	throttle.failures = 0
	throttle.lockedUntil = time.Time{}
}

// LockFor tính thời gian khoá sau lần sai thứ failures: chưa tới threshold → false; ngược lại BaseLock × 2^(failures − threshold),
// tối đa MaxLock.
func LockFor(failures, threshold int32) (time.Duration, bool) {
	if failures < threshold {
		return 0, false
	}
	lockFor := BaseLock << min(failures-threshold, 16)
	return min(lockFor, MaxLock), true
}

// AccountThrottleKey là khoá đếm theo định danh đăng nhập đã chuẩn hoá: lưu SHA-256, không lưu email/username thô.
func AccountThrottleKey(normalizedLogin string) string { return "acct:" + sha256Hex(normalizedLogin) }

// IPThrottleKey là khoá đếm đăng nhập sai theo IP (đã qua NormalizeIP).
func IPThrottleKey(ip string) string { return "ip:" + ip }

// RegisterThrottleKey là khoá đếm lượt đăng ký/gửi email theo IP (đã qua NormalizeIP), tách khỏi bộ đếm đăng nhập sai.
func RegisterThrottleKey(ip string) string { return "reg:" + ip }

// VerifyEmailThrottleKey là khoá đếm lượt gửi lại mã xác minh theo email đã chuẩn hoá (SHA-256).
func VerifyEmailThrottleKey(normalizedEmail string) string {
	return "vmail:" + sha256Hex(normalizedEmail)
}

// PasswordResetThrottleKey là khoá đếm lượt yêu cầu đặt lại mật khẩu theo email đã chuẩn hoá (SHA-256).
func PasswordResetThrottleKey(normalizedEmail string) string {
	return "pwreset:" + sha256Hex(normalizedEmail)
}

// PasswordChangeThrottleKey là khoá đếm mật khẩu hiện tại nhập sai khi đổi mật khẩu của tài khoản.
func PasswordChangeThrottleKey(accountID string) string { return "pwd:" + accountID }

// MFAThrottleKey là khoá đếm mã MFA sai của tài khoản.
func MFAThrottleKey(accountID string) string { return "mfa:" + accountID }

// NormalizeIP kiểm ip do BFF chuyển tiếp và trả dạng dùng làm khoá đếm: IPv4 (kể cả IPv4-mapped) giữ nguyên địa chỉ, IPv6 gom
// theo /64 (một khách thường có cả dải /64, đổi địa chỉ không né được khoá). Trả false nếu rỗng hoặc sai dạng (finding 173.59).
func NormalizeIP(ip string) (string, bool) {
	address, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return "", false
	}
	address = address.Unmap().WithZone("")
	if address.Is4() {
		return address.String(), true
	}
	prefix, err := address.Prefix(64)
	if err != nil {
		return "", false
	}
	return prefix.String(), true
}

func sha256Hex(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}
