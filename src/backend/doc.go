// Package backend là gốc module Go của Minibox (CR #595, spec §5.1, §8.1).
//
// Bố cục: pkg/ (building blocks hạ tầng), services/<svc>/ (cmd, contracts, internal/{domain, app, store, api}),
// bff/{shop,admin}/, gateway/, tools/. Mỗi service/BFF/gateway là một binary, build bằng go.Dockerfile.
// Gói này chỉ mang tài liệu để `go vet ./...` và `go test ./...` có gói chạy khi module chưa có code.
package backend
