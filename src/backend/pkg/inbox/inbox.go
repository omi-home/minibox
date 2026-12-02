// Package inbox là phía nhận của outbox (spec §2.1, CR #595): Consumer nhận message từ queue RabbitMQ, khử trùng theo
// message id bằng bảng inbox trong cùng transaction với handler (uow.Do), retry có backoff, quá số lần thì chuyển
// dead-letter queue <queue>.dead-letter.
//
// Bảng tạo bằng migration từ templates/service/database/scripts/migrations/0003_outbox-inbox.sql. Handler nằm ở tầng consumer của service, gọi app.
package inbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel/propagation"

	"minibox/pkg/audit"
	"minibox/pkg/uow"
)

// Delivery là một message nhận được.
type Delivery struct {
	// MessageID là message_id do outbox bên gửi đặt; khoá khử trùng.
	MessageID string
	// Type là tên sự kiện có phiên bản, vd. "localization.LocaleChanged.v1".
	Type string
	// Body là JSON của sự kiện.
	Body []byte
}

// Handler xử lý một message trong transaction của uow.Do (ctx mang transaction, đánh dấu audit.AsSystem). Trả lỗi thì
// transaction rollback và message được thử lại. Phải idempotent theo nội dung: message có thể tới lại sau khi đã commit
// nếu ack bị mất (bảng inbox chặn phần lớn trường hợp này).
type Handler func(ctx context.Context, delivery Delivery) error

// ErrMissingMessageID là lỗi khi message không có MessageId nên không khử trùng được; Consumer chuyển thẳng dead-letter.
var ErrMissingMessageID = errors.New("inbox: message thiếu message id")

// Consumer nhận message từ một queue bền bind vào các exchange fanout. Mỗi lúc xử lý một message (prefetch 1).
type Consumer struct {
	url        string
	queue      string
	exchanges  []string
	unitOfWork *uow.UnitOfWork
	handler    Handler
	// MaxAttempts là số lần xử lý tối đa trước khi chuyển dead-letter; Backoff là thời gian chờ trước lần thử thứ hai,
	// nhân đôi sau mỗi lần lỗi. Reconnect là thời gian chờ trước khi kết nối lại broker.
	MaxAttempts int
	Backoff     time.Duration
	Reconnect   time.Duration
}

// NewConsumer tạo Consumer đọc queue (vd. "catalog.locale-changed") bind vào exchanges (tên sự kiện), xử lý bằng handler trong
// transaction của unitOfWork. Mặc định 5 lần thử, backoff 1 giây, kết nối lại sau 5 giây.
func NewConsumer(url, queue string, exchanges []string, unitOfWork *uow.UnitOfWork, handler Handler) *Consumer {
	return &Consumer{url: url, queue: queue, exchanges: exchanges, unitOfWork: unitOfWork, handler: handler,
		MaxAttempts: 5, Backoff: time.Second, Reconnect: 5 * time.Second}
}

// Handle xử lý delivery đúng một lần cho queue của consumer: trong một transaction ghi (queue, message id) vào inbox rồi gọi
// handler. Đã có trong inbox thì bỏ qua và trả duplicate = true; queue khác của cùng service vẫn nhận message đó. Handler lỗi thì rollback cả dòng inbox để lần sau xử lý lại.
func (consumer *Consumer) Handle(ctx context.Context, delivery Delivery) (duplicate bool, err error) {
	if delivery.MessageID == "" {
		return false, ErrMissingMessageID
	}
	err = consumer.unitOfWork.Do(audit.AsSystem(ctx), func(ctx context.Context) error {
		tx, _ := uow.Tx(ctx)
		tag, err := tx.Exec(ctx, "INSERT INTO inbox (queue, message_id, type) VALUES ($1, $2, $3) ON CONFLICT (queue, message_id) DO NOTHING",
			consumer.queue, delivery.MessageID, delivery.Type)
		if err != nil {
			return fmt.Errorf("inbox: ghi %s: %w", delivery.MessageID, err)
		}
		if tag.RowsAffected() == 0 {
			duplicate = true
			return nil
		}
		return consumer.handler(ctx, delivery)
	})
	return duplicate, err
}

// Run khai topology (queue, dead-letter queue, exchange fanout, binding) và tiêu thụ queue tới khi ctx bị huỷ; mất kết nối
// thì log rồi kết nối lại. Gọi trong goroutine từ cmd/<svc>.
func (consumer *Consumer) Run(ctx context.Context) {
	for {
		err := consumer.consume(ctx)
		if ctx.Err() != nil {
			return
		}
		slog.ErrorContext(ctx, "inbox: mất kết nối RabbitMQ, thử lại", "queue", consumer.queue, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(consumer.Reconnect):
		}
	}
}

func (consumer *Consumer) consume(ctx context.Context) error {
	connection, err := amqp.Dial(consumer.url)
	if err != nil {
		return fmt.Errorf("kết nối: %w", err)
	}
	defer func() { _ = connection.Close() }()
	channel, err := connection.Channel()
	if err != nil {
		return fmt.Errorf("mở channel: %w", err)
	}
	if err := consumer.declare(channel); err != nil {
		return err
	}
	if err := channel.Qos(1, 0, false); err != nil {
		return fmt.Errorf("đặt prefetch: %w", err)
	}
	deliveries, err := channel.ConsumeWithContext(ctx, consumer.queue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", consumer.queue, err)
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case message, open := <-deliveries:
			if !open {
				return errors.New("channel đã đóng")
			}
			consumer.process(ctx, message)
		}
	}
}

// declare khai queue bền có dead-letter sang <queue>.dead-letter qua default exchange, rồi bind vào từng exchange fanout.
// ponytail: service tự khai topology; production chuyển sang IaC và bỏ quyền configure (finding 173.26).
func (consumer *Consumer) declare(channel *amqp.Channel) error {
	deadLetterQueue := consumer.queue + ".dead-letter"
	if _, err := channel.QueueDeclare(deadLetterQueue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("khai %s: %w", deadLetterQueue, err)
	}
	arguments := amqp.Table{"x-dead-letter-exchange": "", "x-dead-letter-routing-key": deadLetterQueue}
	if _, err := channel.QueueDeclare(consumer.queue, true, false, false, false, arguments); err != nil {
		return fmt.Errorf("khai %s: %w", consumer.queue, err)
	}
	for _, exchange := range consumer.exchanges {
		if err := channel.ExchangeDeclare(exchange, amqp.ExchangeFanout, true, false, false, false, nil); err != nil {
			return fmt.Errorf("khai exchange %s: %w", exchange, err)
		}
		if err := channel.QueueBind(consumer.queue, "", exchange, false, nil); err != nil {
			return fmt.Errorf("bind %s → %s: %w", exchange, consumer.queue, err)
		}
	}
	return nil
}

// process thử Handle tối đa MaxAttempts lần với backoff mũ rồi ack; hết lượt (hoặc thiếu message id) thì nack không
// requeue để broker chuyển dead-letter. ctx bị huỷ giữa chừng thì để nguyên (broker giao lại khi đóng kết nối).
// ponytail: chờ backoff ngay trong consumer (prefetch 1) nên queue đứng trong lúc chờ; đủ cho tải hiện tại, cần thông lượng
// thì chuyển sang retry queue có TTL.
func (consumer *Consumer) process(ctx context.Context, message amqp.Delivery) {
	carrier := propagation.MapCarrier{}
	for name, value := range message.Headers {
		if text, ok := value.(string); ok {
			carrier[name] = text
		}
	}
	ctx = propagation.TraceContext{}.Extract(ctx, carrier) // chỉ nhận traceparent, bỏ baggage từ bên gửi
	delivery := Delivery{MessageID: message.MessageId, Type: message.Type, Body: message.Body}
	wait := consumer.Backoff
	for attempt := 1; ; attempt++ {
		duplicate, err := consumer.Handle(ctx, delivery)
		if err == nil {
			if duplicate {
				slog.InfoContext(ctx, "inbox: bỏ qua message trùng", "message_id", delivery.MessageID, "type", delivery.Type)
			}
			if ackErr := message.Ack(false); ackErr != nil {
				slog.ErrorContext(ctx, "inbox: ack lỗi", "message_id", delivery.MessageID, "error", ackErr)
			}
			return
		}
		if ctx.Err() != nil {
			return
		}
		if attempt >= consumer.MaxAttempts || errors.Is(err, ErrMissingMessageID) {
			slog.ErrorContext(ctx, "inbox: chuyển dead-letter", "queue", consumer.queue, "message_id", delivery.MessageID,
				"type", delivery.Type, "attempts", attempt, "error", err)
			if nackErr := message.Nack(false, false); nackErr != nil {
				slog.ErrorContext(ctx, "inbox: nack lỗi", "message_id", delivery.MessageID, "error", nackErr)
			}
			return
		}
		slog.WarnContext(ctx, "inbox: xử lý lỗi, thử lại", "message_id", delivery.MessageID, "attempt", attempt, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait *= 2
	}
}
