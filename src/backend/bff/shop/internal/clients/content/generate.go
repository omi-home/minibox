// Package content là client Go sinh từ contracts/openapi/content.yaml bằng oapi-codegen (spec §6.5), chỉ route công khai
// bff-shop dùng; không sửa tay client.gen.go.
package content

//go:generate go tool oapi-codegen -config oapi-codegen.yaml ../../../../../../../contracts/openapi/content.yaml
