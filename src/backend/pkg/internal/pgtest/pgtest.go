// Package pgtest dựng PostgreSQL 18 tạm (testcontainers-go) cho test tích hợp của pkg; chỉ dùng trong *_test.go.
package pgtest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// Main chạy m với một container PostgreSQL dùng chung cho cả gói, gán chuỗi kết nối superuser vào *adminConnectionString rồi os.Exit.
// Trên CI Windows (runner chỉ chạy Windows container) bỏ qua cả gói; không có Docker thì báo rõ và exit 1.
func Main(m *testing.M, adminConnectionString *string) {
	if os.Getenv("CI") != "" && runtime.GOOS == "windows" {
		fmt.Println("bỏ qua: CI Windows không chạy được container Linux; test PostgreSQL chạy ở job Linux")
		os.Exit(0)
	}
	ctx := context.Background()
	container, err := postgres.Run(ctx, "postgres:18-alpine", postgres.WithDatabase("minibox"), postgres.BasicWaitStrategies())
	if err != nil {
		fmt.Fprintf(os.Stderr, "test cần Docker đang chạy để dựng PostgreSQL tạm: %v\n", err)
		os.Exit(1)
	}
	if *adminConnectionString, err = container.ConnectionString(ctx, "sslmode=disable"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

// DB tạo database mới trong container, chạy schemaSQL (nếu có) rồi trả chuỗi kết nối superuser tới database đó.
func DB(t testing.TB, adminConnectionString, schemaSQL string) string {
	t.Helper()
	name := "t" + strings.ReplaceAll(uuid.NewString(), "-", "")
	Exec(t, adminConnectionString, "CREATE DATABASE "+name)
	parsedURL, err := url.Parse(adminConnectionString)
	if err != nil {
		t.Fatal(err)
	}
	parsedURL.Path = "/" + name
	connectionString := parsedURL.String()
	if schemaSQL != "" {
		Exec(t, connectionString, schemaSQL)
	}
	return connectionString
}

// Exec chạy sql (nhiều câu lệnh được) trên connectionString; lỗi làm test fail.
func Exec(t testing.TB, connectionString, sql string) {
	t.Helper()
	connection, err := pgx.Connect(context.Background(), connectionString)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(context.Background())
	if _, err := connection.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// Scalar trả giá trị cột đầu dòng đầu của sql.
func Scalar[T any](t testing.TB, connectionString, sql string) T {
	t.Helper()
	connection, err := pgx.Connect(context.Background(), connectionString)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(context.Background())
	var value T
	if err := connection.QueryRow(context.Background(), sql).Scan(&value); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return value
}
