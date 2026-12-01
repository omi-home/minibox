// Package localization là client Go sinh từ contracts/openapi/localization.yaml bằng oapi-codegen (spec §6.5); không sửa tay client.gen.go.
package localization

//go:generate go tool oapi-codegen -config oapi-codegen.yaml ../../../../../../../contracts/openapi/localization.yaml
