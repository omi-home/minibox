// Package gen là code sinh từ hợp đồng OpenAPI của service bằng oapi-codegen (spec §6.5); không sửa tay api.gen.go.
package gen

//go:generate go tool oapi-codegen -config oapi-codegen.yaml ../../../../../../../contracts/openapi/localization.yaml
