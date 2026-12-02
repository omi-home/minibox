package inbox

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/testcontainers/testcontainers-go/modules/rabbitmq"

	"minibox/internal/pgtest"
	"minibox/pkg/audit"
	"minibox/pkg/outbox"
	"minibox/pkg/uow"
)

var adminConnectionString string

func TestMain(m *testing.M) { pgtest.Main(m, &adminConnectionString) }

func setup(t *testing.T) (*pgxpool.Pool, string) {
	template, err := os.ReadFile("../../templates/service/database/scripts/migrations/0003_outbox-inbox.sql")
	if err != nil {
		t.Fatal(err)
	}
	connectionString := pgtest.DB(t, adminConnectionString, string(template)+";CREATE TABLE handled (message_id text, actor_is_system boolean);"+
		"CREATE TABLE audit_log (id uuid, occurred_at timestamptz, actor text, action text, aggregate_type text, aggregate_id text, payload jsonb)")
	pool, err := pgxpool.New(context.Background(), connectionString)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, connectionString
}

// recordHandled là việc của handler: ghi trong transaction của Handle.
func recordHandled(ctx context.Context, delivery Delivery) error {
	tx, _ := uow.Tx(ctx)
	// audit.Write(ctx, ...) phải được phép trong consumer: ctx đã đánh dấu AsSystem.
	isSystem := !errors.Is(audit.Write(ctx, audit.Entry{}), audit.ErrNoActor)
	_, err := tx.Exec(ctx, "INSERT INTO handled VALUES ($1, $2)", delivery.MessageID, isSystem)
	return err
}

func Test_ac187_3_handle_khu_trung_va_rollback_khi_handler_loi(t *testing.T) {
	pool, connectionString := setup(t)
	failing := true
	consumer := NewConsumer("", "test", nil, uow.New(pool), func(ctx context.Context, delivery Delivery) error {
		if err := recordHandled(ctx, delivery); err != nil {
			return err
		}
		if failing {
			return errors.New("lỗi tạm thời")
		}
		return nil
	})
	delivery := Delivery{MessageID: "message-1", Type: "test.v1", Body: []byte("{}")}

	if _, err := consumer.Handle(context.Background(), delivery); err == nil {
		t.Fatal("handler lỗi phải trả lỗi")
	}
	if count := pgtest.Scalar[int64](t, connectionString, "SELECT (SELECT count(*) FROM inbox) + (SELECT count(*) FROM handled)"); count != 0 {
		t.Fatal("handler lỗi phải rollback cả inbox lẫn dữ liệu")
	}
	failing = false
	if duplicate, err := consumer.Handle(context.Background(), delivery); duplicate || err != nil {
		t.Fatalf("lần thử lại phải xử lý: duplicate=%v err=%v", duplicate, err)
	}
	if duplicate, err := consumer.Handle(context.Background(), delivery); !duplicate || err != nil {
		t.Fatalf("message trùng id phải bỏ qua: duplicate=%v err=%v", duplicate, err)
	}
	otherQueue := NewConsumer("", "other", nil, uow.New(pool), func(context.Context, Delivery) error { return nil })
	if duplicate, err := otherQueue.Handle(context.Background(), delivery); duplicate || err != nil {
		t.Fatalf("queue khác của cùng service vẫn phải nhận message: duplicate=%v err=%v", duplicate, err)
	}
	if _, err := consumer.Handle(context.Background(), Delivery{Type: "test.v1"}); !errors.Is(err, ErrMissingMessageID) {
		t.Fatalf("thiếu message id: %v", err)
	}
	if rows := pgtest.Scalar[string](t, connectionString, "SELECT string_agg(message_id || ':' || actor_is_system, ',') FROM handled"); rows != "message-1:true" {
		t.Fatalf("handled = %q", rows)
	}
}

func startRabbitMQ(t *testing.T) string {
	t.Helper()
	container, err := rabbitmq.Run(context.Background(), "rabbitmq:4-alpine")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	url, err := container.AmqpURL(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return url
}

func Test_ac187_3_outbox_qua_rabbitmq_toi_inbox_va_dead_letter(t *testing.T) {
	pool, connectionString := setup(t)
	url := startRabbitMQ(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mutex sync.Mutex
	handledTypes := map[string]int{}
	handled := make(chan string, 10)
	consumer := NewConsumer(url, "test.consumer", []string{"good.v1", "poison.v1"}, uow.New(pool), func(ctx context.Context, delivery Delivery) error {
		mutex.Lock()
		handledTypes[delivery.Type]++
		mutex.Unlock()
		if delivery.Type == "poison.v1" {
			return errors.New("luôn lỗi")
		}
		handled <- delivery.Type
		return recordHandled(ctx, delivery)
	})
	consumer.MaxAttempts, consumer.Backoff = 3, 10*time.Millisecond

	// Khai topology trước khi gửi để exchange fanout có queue nhận.
	connection, err := amqp.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	channel, err := connection.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.declare(channel); err != nil {
		t.Fatal(err)
	}
	go consumer.Run(ctx)

	unitOfWork := uow.New(pool)
	if err := unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := outbox.Add(ctx, "poison.v1", map[string]string{}); err != nil {
			return err
		}
		return outbox.Add(ctx, "good.v1", map[string]string{"name": "good"})
	}); err != nil {
		t.Fatal(err)
	}
	publisher := outbox.NewAMQPPublisher(url)
	defer publisher.Close()
	if sent, err := outbox.NewRelay(pool, publisher).RelayOnce(ctx); sent != 2 || err != nil {
		t.Fatalf("relay: sent=%d err=%v", sent, err)
	}

	select {
	case messageType := <-handled:
		if messageType != "good.v1" {
			t.Fatalf("nhận %s", messageType)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("không nhận được good.v1")
	}

	var deadLetter amqp.Delivery
	deadline := time.Now().Add(30 * time.Second)
	for {
		message, ok, err := channel.Get("test.consumer.dead-letter", true)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			deadLetter = message
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("poison.v1 không vào dead-letter queue")
		}
		// Get không chặn: chờ ngắn giữa hai lần hỏi queue.
		time.Sleep(50 * time.Millisecond)
	}
	if deadLetter.Type != "poison.v1" || deadLetter.MessageId == "" {
		t.Fatalf("dead letter = %s %q", deadLetter.Type, deadLetter.MessageId)
	}
	mutex.Lock()
	poisonAttempts := handledTypes["poison.v1"]
	mutex.Unlock()
	if poisonAttempts != 3 {
		t.Fatalf("poison.v1 phải thử đúng MaxAttempts = 3 lần, thử %d", poisonAttempts)
	}
	if rows := pgtest.Scalar[string](t, connectionString, "SELECT string_agg(type, ',') FROM inbox"); rows != "good.v1" {
		t.Fatalf("inbox chỉ có message xử lý thành công: %q", rows)
	}
}
