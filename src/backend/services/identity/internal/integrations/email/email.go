// Package email cài app.EmailSender (spec §7.3, provider chờ OPEN-04): SMTP không xác thực cho dev/staging (Mailpit) và fake giữ
// email trong bộ nhớ cho test. Production từ chối fake ở cmd.
package email

import (
	"context"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"sync"
	"time"

	"minibox/services/identity/internal/app"
)

// SMTPSender gửi email văn bản thuần qua SMTP không xác thực.
// ponytail: không TLS/xác thực, đủ cho Mailpit; thêm khi chọn provider thật (OPEN-04).
type SMTPSender struct {
	address string
	from    mail.Address
}

// NewSMTPSender tạo sender tới address (host:port) với địa chỉ gửi from (vd. "Minibox <no-reply@minibox.local>").
// Lỗi nếu from sai định dạng.
func NewSMTPSender(address, from string) (*SMTPSender, error) {
	parsed, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("email: địa chỉ gửi %q: %w", from, err)
	}
	return &SMTPSender{address: address, from: *parsed}, nil
}

// Send gửi message; ctx giới hạn thời gian kết nối (tối đa 10 giây). Người nhận/tiêu đề chứa ký tự xuống dòng bị từ chối
// (chống chèn header).
func (sender *SMTPSender) Send(ctx context.Context, message app.EmailMessage) error {
	if strings.ContainsAny(message.To+message.Subject, "\r\n") {
		return fmt.Errorf("email: người nhận hoặc tiêu đề chứa xuống dòng")
	}
	recipient, err := mail.ParseAddress(message.To)
	if err != nil {
		return fmt.Errorf("email: người nhận: %w", err)
	}
	dialContext, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	connection, err := (&net.Dialer{}).DialContext(dialContext, "tcp", sender.address)
	if err != nil {
		return fmt.Errorf("email: kết nối SMTP: %w", err)
	}
	deadline, _ := dialContext.Deadline()
	_ = connection.SetDeadline(deadline)
	host, _, _ := net.SplitHostPort(sender.address)
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		_ = connection.Close()
		return fmt.Errorf("email: SMTP: %w", err)
	}
	defer client.Close()
	body := "From: " + sender.from.String() + "\r\nTo: " + recipient.String() + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", message.Subject) +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" +
		strings.ReplaceAll(message.Body, "\n", "\r\n")
	if err := client.Mail(sender.from.Address); err != nil {
		return fmt.Errorf("email: MAIL FROM: %w", err)
	}
	if err := client.Rcpt(recipient.Address); err != nil {
		return fmt.Errorf("email: RCPT TO: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("email: DATA: %w", err)
	}
	if _, err := writer.Write([]byte(body)); err != nil {
		return fmt.Errorf("email: ghi nội dung: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("email: kết thúc DATA: %w", err)
	}
	return client.Quit()
}

// FakeSender giữ email đã "gửi" trong bộ nhớ theo thứ tự (test, dev không có Mailpit). Dùng chung an toàn giữa goroutine.
type FakeSender struct {
	mutex sync.Mutex
	sent  []app.EmailMessage
}

// Send ghi nhận message.
func (sender *FakeSender) Send(_ context.Context, message app.EmailMessage) error {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	sender.sent = append(sender.sent, message)
	return nil
}

// Sent trả bản sao các email đã gửi.
func (sender *FakeSender) Sent() []app.EmailMessage {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	return append([]app.EmailMessage(nil), sender.sent...)
}
