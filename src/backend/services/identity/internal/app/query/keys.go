package query

import (
	"context"
	"strings"

	"minibox/services/identity/internal/app"
)

// GetJWKS công bố khoá công khai đang dùng cho service khác tự kiểm chữ ký access token (chỉ trong mạng nội bộ).
type GetJWKS struct {
	keys app.SigningKeys
}

// NewGetJWKS ghép handler từ key ring (gọi ở cmd/identity).
func NewGetJWKS(keys app.SigningKeys) *GetJWKS { return &GetJWKS{keys: keys} }

// Handle trả phần công khai của các khoá đang công bố (trước, hiện tại, kế tiếp), mới nhất trước.
func (handler *GetJWKS) Handle(context.Context) []app.JSONWebKey { return handler.keys.PublishedKeys() }

// OpenIDConfiguration là discovery tối thiểu: issuer và địa chỉ JWKS.
type OpenIDConfiguration struct {
	Issuer, JWKSURI string
}

// GetOpenIDConfiguration trả discovery của identity.
type GetOpenIDConfiguration struct {
	issuer string
}

// NewGetOpenIDConfiguration ghép handler với issuer (URL nội bộ của identity, khớp claim iss).
func NewGetOpenIDConfiguration(issuer string) *GetOpenIDConfiguration {
	return &GetOpenIDConfiguration{issuer: strings.TrimRight(issuer, "/")}
}

// Handle trả issuer và jwks_uri = issuer + "/.well-known/jwks.json".
func (handler *GetOpenIDConfiguration) Handle(context.Context) OpenIDConfiguration {
	return OpenIDConfiguration{Issuer: handler.issuer, JWKSURI: handler.issuer + "/.well-known/jwks.json"}
}
