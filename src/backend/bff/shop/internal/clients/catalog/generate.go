// Package catalog là client Go sinh từ contracts/openapi/catalog.yaml bằng oapi-codegen (spec §6.5), chỉ các route công khai
// bff-shop dùng; không sửa tay client.gen.go.
package catalog

//go:generate go tool oapi-codegen -config oapi-codegen.yaml ../../../../../../../contracts/openapi/catalog.yaml
