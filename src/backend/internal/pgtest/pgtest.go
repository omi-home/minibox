// Package pgtest dựng PostgreSQL 18 tạm (testcontainers-go) cho test tích hợp của pkg và service; chỉ dùng trong *_test.go.
package pgtest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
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

// testPassword là mật khẩu của role <svc>_migrator/<svc>_app chỉ trong container PostgreSQL tạm của test; không dùng ở môi trường thật.
const testPassword = "test-only-password"

// psqlMetaCommand khớp dòng lệnh psql (\set …) trong bootstrap.sql, không chạy được qua pgx.
var psqlMetaCommand = regexp.MustCompile(`(?m)^\\.*$`)

// ServiceDB tạo database mới và chạy database/bootstrap/bootstrap.sql thật cho service (role <service>_migrator chủ schema,
// <service>_app chỉ DML, search_path = schema), rồi trả chuỗi kết nối của hai role. Bên gọi chạy migrate bằng
// migratorConnectionString và dùng appConnectionString cho code chạy thật (đúng quyền như production).
func ServiceDB(t testing.TB, adminConnectionString, service string) (migratorConnectionString, appConnectionString string) {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	bootstrap, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "..", "database", "bootstrap", "bootstrap.sql"))
	if err != nil {
		t.Fatal(err)
	}
	connectionString := DB(t, adminConnectionString, "")
	parsedURL, err := url.Parse(connectionString)
	if err != nil {
		t.Fatal(err)
	}
	databaseName := strings.TrimPrefix(parsedURL.Path, "/")
	passwords, err := json.Marshal(map[string]string{service + "_migrator": testPassword, service + "_app": testPassword})
	if err != nil {
		t.Fatal(err)
	}
	script := psqlMetaCommand.ReplaceAllString(string(bootstrap), "")
	script = strings.ReplaceAll(script, "DATABASE minibox", "DATABASE "+databaseName)
	settings := fmt.Sprintf("SELECT set_config('minibox.services', '%s', false), set_config('minibox.passwords', '%s', false), "+
		"set_config('minibox.new_passwords', '%s', false);", service, passwords, service+"_migrator,"+service+"_app")
	Exec(t, connectionString, settings+script)
	asRole := func(role string) string {
		roleURL := *parsedURL
		roleURL.User = url.UserPassword(role, testPassword)
		return roleURL.String()
	}
	return asRole(service + "_migrator"), asRole(service + "_app")
}
