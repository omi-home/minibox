package outbox

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"minibox/internal/pgtest"
	"minibox/pkg/uow"
)

var adminConnectionString string

func TestMain(m *testing.M) { pgtest.Main(m, &adminConnectionString) }

// templatePath là mẫu migration thật mà service chép vào services/<svc>/database/.
const templatePath = "../../templates/service/database/scripts/migrations/0003_outbox-inbox.sql"

func readTemplate(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func setup(t *testing.T) (*pgxpool.Pool, string) {
	connectionString := pgtest.DB(t, adminConnectionString, readTemplate(t))
	pool, err := pgxpool.New(context.Background(), connectionString)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, connectionString
}

type recordingPublisher struct {
	published []Message
	failOn    string // Type gửi lỗi
}

func (publisher *recordingPublisher) Publish(_ context.Context, message Message) error {
	if message.Type == publisher.failOn {
		return errors.New("broker không phản hồi")
	}
	publisher.published = append(publisher.published, message)
	return nil
}

func TestAddChiGhiKhiTransactionCommit(t *testing.T) {
	pool, connectionString := setup(t)
	unitOfWork := uow.New(pool)
	if err := unitOfWork.Do(context.Background(), func(ctx context.Context) error {
		return Add(ctx, "catalog.VariantChanged.v1", map[string]string{"variantId": "variant-1"})
	}); err != nil {
		t.Fatal(err)
	}
	_ = unitOfWork.Do(context.Background(), func(ctx context.Context) error {
		_ = Add(ctx, "catalog.VariantChanged.v1", map[string]string{"variantId": "rolled-back"})
		return errors.New("lỗi nghiệp vụ")
	})
	if err := Add(context.Background(), "catalog.VariantChanged.v1", nil); !errors.Is(err, ErrNoTransaction) {
		t.Fatalf("ngoài uow.Do phải lỗi: %v", err)
	}
	if rows := pgtest.Scalar[string](t, connectionString, "SELECT string_agg(payload->>'variantId', ',') FROM outbox"); rows != "variant-1" {
		t.Fatalf("outbox = %q", rows)
	}
}

func TestRelayOnceGuiTheoThuTuVaHenGuiLaiKhiLoi(t *testing.T) {
	pool, connectionString := setup(t)
	unitOfWork := uow.New(pool)
	if err := unitOfWork.Do(context.Background(), func(ctx context.Context) error {
		for _, messageType := range []string{"first.v1", "broken.v1", "third.v1"} {
			if err := Add(ctx, messageType, map[string]string{"name": messageType}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	publisher := &recordingPublisher{failOn: "broken.v1"}
	relay := NewRelay(pool, publisher)

	sent, err := relay.RelayOnce(context.Background())
	if sent != 1 || err == nil || !strings.Contains(err.Error(), "broken.v1") {
		t.Fatalf("lô phải dừng ở message lỗi: sent=%d err=%v", sent, err)
	}
	if len(publisher.published) != 1 || publisher.published[0].Type != "first.v1" || string(publisher.published[0].Payload) != `{"name": "first.v1"}` {
		t.Fatalf("published = %+v", publisher.published)
	}
	state := pgtest.Scalar[string](t, connectionString, `SELECT string_agg(type || ':' || (sent_at IS NOT NULL) || ':' || attempts || ':' ||
		(next_attempt_at > now()) || ':' || coalesce(last_error, '-'), ',' ORDER BY id) FROM outbox`)
	if state != "first.v1:true:0:false:-,broken.v1:false:1:true:broker không phản hồi,third.v1:false:0:false:-" {
		t.Fatalf("outbox = %q", state)
	}

	// Message lỗi chưa tới hạn thử lại thì không chặn message sau.
	publisher.failOn = ""
	if sent, err := relay.RelayOnce(context.Background()); sent != 1 || err != nil || publisher.published[1].Type != "third.v1" {
		t.Fatalf("sent=%d err=%v published=%+v", sent, err, publisher.published)
	}
	// Lỗi kéo dài (attempts rất lớn) không làm tràn power() trong câu UPDATE backoff.
	pgtest.Exec(t, connectionString, "UPDATE outbox SET next_attempt_at = now(), attempts = 5000 WHERE sent_at IS NULL")
	publisher.failOn = "broken.v1"
	if _, err := relay.RelayOnce(context.Background()); err == nil || !strings.Contains(err.Error(), "broker không phản hồi") {
		t.Fatalf("phải ghi được lần lỗi thứ 5001: %v", err)
	}
	publisher.failOn = ""
	pgtest.Exec(t, connectionString, "UPDATE outbox SET next_attempt_at = now() WHERE sent_at IS NULL")
	if sent, err := relay.RelayOnce(context.Background()); sent != 1 || err != nil {
		t.Fatalf("tới hạn phải gửi lại: sent=%d err=%v", sent, err)
	}
	if sent, err := relay.RelayOnce(context.Background()); sent != 0 || err != nil {
		t.Fatalf("đã gửi hết: sent=%d err=%v", sent, err)
	}
}

func TestRelayOnceSongSongKhongGuiTrung(t *testing.T) {
	pool, connectionString := setup(t)
	pgtest.Exec(t, connectionString, `INSERT INTO outbox (id, type, payload)
		SELECT gen_random_uuid(), 'bulk.v1', '{}' FROM generate_series(1, 50)`)
	first, second := &recordingPublisher{}, &recordingPublisher{}
	firstRelay, secondRelay := NewRelay(pool, first), NewRelay(pool, second)
	firstRelay.BatchSize, secondRelay.BatchSize = 10, 10
	done := make(chan error, 2)
	for _, relay := range []*Relay{firstRelay, secondRelay} {
		go func() {
			for {
				sent, err := relay.RelayOnce(context.Background())
				if err != nil || sent == 0 {
					done <- err
					return
				}
			}
		}()
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	for _, message := range append(first.published, second.published...) {
		if seen[message.ID] {
			t.Fatalf("message %s gửi hai lần", message.ID)
		}
		seen[message.ID] = true
	}
	if len(seen) != 50 {
		t.Fatalf("gửi %d/50 message", len(seen))
	}
}
