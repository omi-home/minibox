package uow

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"minibox/internal/pgtest"
)

var adminConnectionString string

func TestMain(m *testing.M) { pgtest.Main(m, &adminConnectionString) }

func setup(t *testing.T) (*UnitOfWork, string) {
	connectionString := pgtest.DB(t, adminConnectionString, "CREATE TABLE item (name text PRIMARY KEY)")
	pool, err := pgxpool.New(context.Background(), connectionString)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return New(pool), connectionString
}

// insertItem là việc của tầng store: lấy transaction từ ctx.
func insertItem(ctx context.Context, name string) error {
	tx, ok := Tx(ctx)
	if !ok {
		return errors.New("ngoài transaction")
	}
	_, err := tx.Exec(ctx, "INSERT INTO item VALUES ($1)", name)
	return err
}

func Test_ac187_2_do_commit_khi_thanh_cong_rollback_khi_loi_hoac_panic(t *testing.T) {
	unitOfWork, connectionString := setup(t)
	if err := unitOfWork.Do(context.Background(), func(ctx context.Context) error { return insertItem(ctx, "committed") }); err != nil {
		t.Fatal(err)
	}
	businessError := errors.New("lỗi nghiệp vụ")
	err := unitOfWork.Do(context.Background(), func(ctx context.Context) error {
		_ = insertItem(ctx, "rolled-back-by-error")
		return businessError
	})
	if !errors.Is(err, businessError) {
		t.Fatalf("lỗi phải đi tiếp nguyên vẹn: %v", err)
	}
	func() {
		defer func() { _ = recover() }()
		_ = unitOfWork.Do(context.Background(), func(ctx context.Context) error {
			_ = insertItem(ctx, "rolled-back-by-panic")
			panic("nổ")
		})
	}()
	if names := pgtest.Scalar[string](t, connectionString, "SELECT string_agg(name, ',' ORDER BY name) FROM item"); names != "committed" {
		t.Fatalf("chỉ bản ghi thành công được commit, có %q", names)
	}
}

func TestDoLongNhauDungChungTransaction(t *testing.T) {
	unitOfWork, connectionString := setup(t)
	err := unitOfWork.Do(context.Background(), func(outerCtx context.Context) error {
		outerTransaction, _ := Tx(outerCtx)
		if err := unitOfWork.Do(outerCtx, func(innerCtx context.Context) error {
			if innerTransaction, _ := Tx(innerCtx); innerTransaction != outerTransaction {
				t.Error("Do lồng phải dùng transaction ngoài")
			}
			return insertItem(innerCtx, "nested")
		}); err != nil {
			return err
		}
		return errors.New("ngoài cùng rollback")
	})
	if err == nil {
		t.Fatal("muốn lỗi")
	}
	if count := pgtest.Scalar[int64](t, connectionString, "SELECT count(*) FROM item"); count != 0 {
		t.Fatal("Do lồng không được tự commit")
	}
	if _, ok := Tx(context.Background()); ok {
		t.Fatal("ngoài Do không có transaction")
	}
}
