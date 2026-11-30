package audit

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"minibox/pkg/currentuser"
	"minibox/pkg/internal/pgtest"
	"minibox/pkg/uow"
)

var adminConnectionString string

func TestMain(m *testing.M) { pgtest.Main(m, &adminConnectionString) }

// auditLogTable giống bảng audit_log của các service (database/schemas/<svc>/tables/audit_log.sql).
const auditLogTable = `CREATE TABLE audit_log (
  id uuid PRIMARY KEY, occurred_at timestamptz NOT NULL, actor text NOT NULL, action text NOT NULL,
  aggregate_type text NOT NULL, aggregate_id text NOT NULL, payload jsonb NOT NULL)`

func TestWrite(t *testing.T) {
	connectionString := pgtest.DB(t, adminConnectionString, auditLogTable)
	pool, err := pgxpool.New(context.Background(), connectionString)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	unitOfWork := uow.New(pool)
	entry := Entry{Action: "AccountRegistered", AggregateType: "Account", AggregateID: "account-1", Payload: map[string]string{"kind": "customer"}}
	writeInTransaction := func(ctx context.Context) error {
		return unitOfWork.Do(ctx, func(ctx context.Context) error { return Write(ctx, entry) })
	}

	if err := writeInTransaction(currentuser.With(context.Background(), currentuser.User{ID: "account-9"})); err != nil {
		t.Fatal(err)
	}
	if err := writeInTransaction(AsSystem(context.Background())); err != nil {
		t.Fatal(err)
	}
	if err := writeInTransaction(context.Background()); !errors.Is(err, ErrNoActor) {
		t.Fatalf("thiếu người thực hiện phải lỗi: %v", err)
	}
	if err := Write(AsSystem(context.Background()), entry); !errors.Is(err, ErrNoTransaction) {
		t.Fatalf("ngoài uow.Do phải lỗi: %v", err)
	}
	rows := pgtest.Scalar[string](t, connectionString, "SELECT string_agg(actor || ':' || action || ':' || (payload->>'kind'), ',' ORDER BY id) FROM audit_log")
	if rows != "account-9:AccountRegistered:customer,system:AccountRegistered:customer" {
		t.Fatalf("audit_log = %q", rows)
	}
}
