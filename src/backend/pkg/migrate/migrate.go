// Package migrate chạy script SQL thuần của một service lên schema của nó (spec §4.4, CR #595).
//
// Script nằm trong fs.FS (thường là embed.FS) với đường dẫn giữ nguyên dưới services/<svc>/database/:
// scripts/pre-deployment/ → scripts/migrations/ → scripts/post-deployment/, trong mỗi nhóm theo tên, mỗi script một transaction.
// Journal <svc>.schema_versions dùng tiếp nguyên dạng bảng DbUp (.NET) đã tạo nên script cũ không chạy lại;
// chỉ script migrations/ được ghi (chạy một lần), Pre/Post-Deployment chạy mọi lần nên phải idempotent.
package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"regexp"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Flag là cờ dòng lệnh bật chế độ migrate của service.
const Flag = "--migrate"

// ConnectionStringEnv là biến môi trường chứa chuỗi kết nối role <svc>_migrator; job deploy cấp từ secret, runtime không dùng.
const ConnectionStringEnv = "MINIBOX_MIGRATOR_CONNECTION"

// schemaNamePattern giới hạn tên schema để ghép an toàn vào định danh SQL.
var schemaNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Migrate chạy Pre-Deployment, các migration chưa có trong journal rồi Post-Deployment lên schema bằng connectionString
// (role <svc>_migrator, chủ schema). schema phải khớp ^[a-z][a-z0-9_]*$ (luôn là hằng số trong code).
// Script lỗi: transaction của nó rollback, không ghi journal, các script sau không chạy; lỗi trả về nêu tên script.
// Chạy lại khi không có script mới không đổi gì ngoài tác dụng của Pre/Post-Deployment.
// Các lượt chạy đồng thời trên cùng schema nối đuôi nhau bằng advisory lock.
func Migrate(ctx context.Context, connectionString, schema string, scripts fs.FS) error {
	if !schemaNamePattern.MatchString(schema) {
		return fmt.Errorf("migrate: schema %q không hợp lệ", schema)
	}
	connection, err := pgx.Connect(ctx, connectionString)
	if err != nil {
		return fmt.Errorf("migrate %s: kết nối: %w", schema, err)
	}
	defer connection.Close(ctx)
	// Hai job --migrate cùng lúc: job sau chờ job trước xong rồi đọc journal mới. Khoá phiên tự nhả khi đóng kết nối.
	if _, err := connection.Exec(ctx, "SELECT pg_advisory_lock(hashtext('minibox.migrate.' || $1))", schema); err != nil {
		return fmt.Errorf("migrate %s: khoá: %w", schema, err)
	}

	table := pgx.Identifier{schema, "schema_versions"}.Sanitize()
	// Cột và khoá chính giống hệt bảng DbUp tạo trước đây (PostgresqlTableJournal).
	// #nosec G202 -- định danh qua regex ở trên + Sanitize, không có input người dùng.
	if _, err := connection.Exec(ctx, `CREATE TABLE IF NOT EXISTS `+table+` (
  schemaversionsid serial NOT NULL,
  scriptname character varying(255) NOT NULL,
  applied timestamp without time zone NOT NULL,
  CONSTRAINT "PK_schema_versions_Id" PRIMARY KEY (schemaversionsid))`); err != nil {
		return fmt.Errorf("migrate %s: tạo journal: %w", schema, err)
	}
	rows, _ := connection.Query(ctx, `SELECT scriptname FROM `+table) // #nosec G202 -- như trên
	applied, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("migrate %s: đọc journal: %w", schema, err)
	}

	for _, group := range []struct {
		dir     string
		journal bool
	}{{"scripts/pre-deployment", false}, {"scripts/migrations", true}, {"scripts/post-deployment", false}} {
		names, err := fs.Glob(scripts, group.dir+"/*.sql")
		if err != nil {
			return fmt.Errorf("migrate %s: liệt kê %s: %w", schema, group.dir, err)
		}
		slices.Sort(names)
		for _, name := range names {
			if group.journal && slices.Contains(applied, name) {
				continue
			}
			sql, err := fs.ReadFile(scripts, name)
			if err != nil {
				return fmt.Errorf("migrate %s: đọc %s: %w", schema, name, err)
			}
			err = pgx.BeginFunc(ctx, connection, func(tx pgx.Tx) error {
				// Exec không tham số dùng simple protocol: một script nhiều câu lệnh, dollar-quote giữ nguyên.
				if _, err := tx.Exec(ctx, string(sql)); err != nil {
					return err
				}
				if !group.journal {
					return nil
				}
				// Giờ UTC không múi giờ như DbUp ghi.
				_, err := tx.Exec(ctx, `INSERT INTO `+table+` (scriptname, applied) VALUES ($1, now() AT TIME ZONE 'UTC')`, name) // #nosec G202 -- như trên
				return err
			})
			if err != nil {
				return fmt.Errorf("migrate %s: script %s: %w", schema, name, err)
			}
			fmt.Fprintf(os.Stdout, "migrate %s: %s\n", schema, name)
		}
	}
	return nil
}

// RunIfRequested chạy Migrate khi args có Flag, với chuỗi kết nối lấy từ biến môi trường ConnectionStringEnv.
// ok = false nếu không có cờ (service chạy bình thường); ngược lại code là exit code: 0 thành công, 1 lỗi hoặc thiếu ConnectionStringEnv
// (lỗi ghi log JSON của job migrate). Dùng đầu main.go:
//
//	if code, ok := migrate.RunIfRequested(os.Args[1:], "order", scripts); ok { os.Exit(code) }
func RunIfRequested(args []string, schema string, scripts fs.FS) (code int, ok bool) {
	if !slices.Contains(args, Flag) {
		return 0, false
	}
	err := errors.New("migrate: thiếu biến môi trường " + ConnectionStringEnv)
	if connectionString := os.Getenv(ConnectionStringEnv); connectionString != "" {
		err = Migrate(context.Background(), connectionString, schema, scripts)
	}
	if err != nil {
		slog.Error("migrate lỗi", "schema", schema, "error", err)
		return 1, true
	}
	return 0, true
}
