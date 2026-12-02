// Package store cài các port của app bằng pgx + sqlc (spec §5.1): repository aggregate (trong uow.Do, transaction lấy bằng
// uow.Tx) và read query chiếu thẳng DTO. Chỉ query có tham số, không ghép chuỗi SQL.
package store

//go:generate go tool sqlc generate
