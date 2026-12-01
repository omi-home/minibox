// Package identity là client Go sinh từ contracts/openapi/identity.yaml bằng oapi-codegen (spec §6.5); không sửa tay client.gen.go.
package identity

//go:generate go tool oapi-codegen -config oapi-codegen.yaml ../../../../../../../contracts/openapi/identity.yaml
