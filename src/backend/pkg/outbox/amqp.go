package outbox

import (
	"context"
	"fmt"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
)

// AMQPPublisher gửi message tới exchange fanout trùng tên Type trên RabbitMQ, bật publisher confirm. Kết nối mở khi gửi lần
// đầu và mở lại sau lỗi. Dùng chung an toàn giữa goroutine (gửi nối đuôi nhau).
type AMQPPublisher struct {
	url string

	mutex             sync.Mutex // bảo vệ các trường dưới
	connection        *amqp.Connection
	channel           *amqp.Channel
	declaredExchanges map[string]bool
}

// NewAMQPPublisher tạo publisher tới RabbitMQ ở url (amqp://user:pass@host:5672/, credential từ secret).
func NewAMQPPublisher(url string) *AMQPPublisher {
	return &AMQPPublisher{url: url}
}

// Publish khai exchange fanout bền message.Type (lần đầu), gửi message bền với MessageId = message.ID, header là
// message.Headers, rồi chờ broker xác nhận. Broker từ chối (nack) hoặc lỗi kết nối trả lỗi và đóng kết nối để lần sau mở lại.
func (publisher *AMQPPublisher) Publish(ctx context.Context, message Message) error {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	if err := publisher.publish(ctx, message); err != nil {
		publisher.closeLocked()
		return err
	}
	return nil
}

func (publisher *AMQPPublisher) publish(ctx context.Context, message Message) error {
	if publisher.channel == nil || publisher.channel.IsClosed() {
		publisher.closeLocked()
		connection, err := amqp.Dial(publisher.url)
		if err != nil {
			return fmt.Errorf("kết nối RabbitMQ: %w", err)
		}
		channel, err := connection.Channel()
		if err != nil {
			_ = connection.Close()
			return fmt.Errorf("mở channel: %w", err)
		}
		if err := channel.Confirm(false); err != nil {
			_ = connection.Close()
			return fmt.Errorf("bật publisher confirm: %w", err)
		}
		publisher.connection, publisher.channel, publisher.declaredExchanges = connection, channel, map[string]bool{}
	}
	// ponytail: service tự khai exchange; production chuyển topology sang IaC và bỏ quyền configure (finding 173.26).
	if !publisher.declaredExchanges[message.Type] {
		if err := publisher.channel.ExchangeDeclare(message.Type, amqp.ExchangeFanout, true, false, false, false, nil); err != nil {
			return fmt.Errorf("khai exchange %s: %w", message.Type, err)
		}
		publisher.declaredExchanges[message.Type] = true
	}
	headers := amqp.Table{}
	for name, value := range message.Headers {
		headers[name] = value
	}
	confirmation, err := publisher.channel.PublishWithDeferredConfirmWithContext(ctx, message.Type, "", false, false, amqp.Publishing{
		MessageId:    message.ID,
		Type:         message.Type,
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Headers:      headers,
		Body:         message.Payload,
	})
	if err != nil {
		return fmt.Errorf("gửi: %w", err)
	}
	acknowledged, err := confirmation.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("chờ xác nhận: %w", err)
	}
	if !acknowledged {
		return fmt.Errorf("broker từ chối message %s", message.ID)
	}
	return nil
}

// Close đóng kết nối RabbitMQ (gọi khi tắt service).
func (publisher *AMQPPublisher) Close() {
	publisher.mutex.Lock()
	defer publisher.mutex.Unlock()
	publisher.closeLocked()
}

func (publisher *AMQPPublisher) closeLocked() {
	if publisher.connection != nil {
		_ = publisher.connection.Close()
	}
	publisher.connection, publisher.channel = nil, nil
}
