// Package api là tầng HTTP mỏng của service identity: cài interface sinh từ contracts/openapi/identity.yaml (gen), mỗi handler map
// request → input → gọi app → map output; lỗi trả về được httpx ánh xạ sang RFC 9457. Không import store (spec §5.1).
package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"minibox/pkg/apperr"
	"minibox/pkg/authz"
	"minibox/pkg/currentuser"
	"minibox/pkg/httpx"
	"minibox/pkg/idempotency"
	"minibox/pkg/uow"
	"minibox/services/identity/internal/api/gen"
	"minibox/services/identity/internal/app/command"
	"minibox/services/identity/internal/app/query"
	"minibox/services/identity/internal/domain"
)

// ErrRequestInvalid là lỗi khi request lệch hợp đồng OpenAPI (thiếu trường, sai kiểu, JSON hỏng).
var ErrRequestInvalid = apperr.New(apperr.Validation, "request.invalid", "Request không đúng hợp đồng API.")

// sensitiveMaxAge là tuổi tối đa của lần xác thực có MFA cho thao tác nhạy cảm (đổi phân công, tắt MFA; spec §3.5).
const sensitiveMaxAge = 5 * time.Minute

// routePolicy là luật của một route: check chạy trên ctx trước handler (nil = công khai); idempotent bọc Idempotency-Key.
type routePolicy struct {
	check      func(ctx context.Context) error
	idempotent bool
}

var (
	// public: không đòi đăng nhập. /auth/* không dùng Idempotency-Key: đếm sai phải được lưu cả khi trả lỗi (middleware rollback
	// khi ≥ 400), lệnh tự idempotent hoặc mở phiên mới mỗi lần, và khoá idempotency ẩn danh dùng chung (finding 173.27, 173.29).
	public = routePolicy{}
	// signedInWithoutMFA: chỉ đăng ký/xác minh MFA mới được dùng phiên nhân viên chưa có mfa (finding 173.70; TestChiRouteMFABoQuaMFA).
	signedInWithoutMFA = routePolicy{check: signedIn}
	// authenticated: đã đăng nhập; nhân viên phải có mfa (authz.Authenticated).
	authenticated = routePolicy{check: authz.Authenticated}
)

// routePolicies khai luật của từng route (mẫu ServeMux "METHOD /path"). Route không có trong bảng bị chặn 403 (fail-closed);
// TestMoiRouteCoLuat bắt route mới quên khai.
var routePolicies = map[string]routePolicy{
	"GET /.well-known/openid-configuration":                         public,
	"GET /.well-known/jwks.json":                                    public,
	"POST /auth/register":                                           public,
	"POST /auth/email/verify":                                       public,
	"POST /auth/email/resend":                                       public,
	"POST /auth/password/forgot":                                    public,
	"POST /auth/password/reset":                                     public,
	"POST /auth/password/change":                                    authenticated,
	"POST /auth/login":                                              public,
	"POST /auth/social/login":                                       public,
	"POST /auth/social/link/code":                                   public,
	"POST /auth/social/link/verify":                                 public,
	"POST /auth/refresh":                                            public,
	"POST /auth/logout":                                             public,
	"POST /auth/social/link":                                        authenticated,
	"DELETE /auth/social/{provider}":                                authenticated,
	"POST /auth/mfa/verify":                                         signedInWithoutMFA,
	"POST /auth/mfa/enrollment":                                     signedInWithoutMFA,
	"POST /auth/mfa/enrollment/confirm":                             signedInWithoutMFA,
	"POST /auth/mfa/disable":                                        {check: authz.RecentMFA(sensitiveMaxAge)},
	"GET /me/preferences":                                           authenticated,
	"PUT /me/preferences":                                           {check: authz.Authenticated, idempotent: true},
	"GET /me/profile":                                               authenticated,
	"PUT /me/profile":                                               {check: authz.Authenticated, idempotent: true},
	"GET /me/addresses":                                             authenticated,
	"POST /me/addresses":                                            {check: authz.Authenticated, idempotent: true},
	"PUT /me/addresses/{addressId}":                                 {check: authz.Authenticated, idempotent: true},
	"DELETE /me/addresses/{addressId}":                              {check: authz.Authenticated, idempotent: true},
	"POST /admin/accounts/{accountId}/assignments":                  {check: manageAssignments, idempotent: true},
	"DELETE /admin/accounts/{accountId}/assignments/{role}/{scope}": {check: manageAssignments, idempotent: true},
}

// signedIn đòi người gọi đã đăng nhập, kể cả nhân viên chưa có mfa (để đăng ký/xác minh MFA). Trả authz.ErrUnauthenticated.
func signedIn(ctx context.Context) error {
	if _, ok := currentuser.From(ctx); !ok {
		return authz.ErrUnauthenticated
	}
	return nil
}

// manageAssignments đòi identity.assignment.manage ở bất kỳ phạm vi (phạm vi của phân công kiểm trong lệnh) và MFA trong 5 phút.
func manageAssignments(ctx context.Context) error {
	if err := authz.Permission(domain.AssignmentManagePermission)(ctx); err != nil {
		return err
	}
	return authz.RecentMFA(sensitiveMaxAge)(ctx)
}

// Server cài gen.StrictServerInterface bằng các handler của app (một handler mỗi route).
type Server struct {
	handlers Handlers
}

// Handlers là các handler app mà Server cài thành route (ghép ở cmd/identity).
type Handlers struct {
	Register                *command.Register
	VerifyEmail             *command.VerifyEmail
	ResendEmailVerification *command.ResendEmailVerification
	ForgotPassword          *command.ForgotPassword
	ResetPassword           *command.ResetPassword
	Login                   *command.Login
	RefreshSession          *command.RefreshSession
	Logout                  *command.Logout
	BeginMFAEnrollment      *command.BeginMFAEnrollment
	ConfirmMFAEnrollment    *command.ConfirmMFAEnrollment
	VerifyMFA               *command.VerifyMFA
	DisableMFA              *command.DisableMFA
	SocialLogin             *command.SocialLogin
	RequestSocialLinkCode   *command.RequestSocialLinkCode
	VerifySocialLink        *command.VerifySocialLink
	LinkSocialLogin         *command.LinkSocialLogin
	UnlinkSocialLogin       *command.UnlinkSocialLogin
	GrantAssignment         *command.GrantAssignment
	RevokeAssignment        *command.RevokeAssignment
	UpdatePreferences       *command.UpdatePreferences
	GetMyPreferences        *query.GetMyPreferences
	UpdateProfile           *command.UpdateProfile
	GetMyProfile            *query.GetMyProfile
	AddressBook             *command.AddressBook
	ListMyAddresses         *query.ListMyAddresses
	ChangePassword          *command.ChangePassword
	GetJWKS                 *query.GetJWKS
	GetOpenIDConfiguration  *query.GetOpenIDConfiguration
}

// NewServer ghép Server từ handler app (gọi ở cmd/identity).
func NewServer(handlers Handlers) *Server { return &Server{handlers: handlers} }

// Handler trả http.Handler của API. Mỗi route chạy theo thứ tự cố định: httpx.Guard(check của route, bỏ qua với route công khai)
// → idempotency.Middleware (route có idempotent, cùng unitOfWork với handler) → validate request theo OpenAPI → handler.
// Recover, OpenTelemetry và authn bọc ngoài ở cmd/identity.
func (server *Server) Handler(unitOfWork *uow.UnitOfWork) (http.Handler, error) {
	spec, err := gen.GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("api: đọc spec nhúng: %w", err)
	}
	validate := nethttpmiddleware.OapiRequestValidatorWithOptions(spec, &nethttpmiddleware.Options{
		SilenceServersWarning: true,
		// Xác thực do authn/authz làm; validator chỉ kiểm hình thức request.
		Options: openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, _ nethttpmiddleware.ErrorHandlerOpts) {
			writeRequestInvalid(w, r, err)
		},
	})
	idempotent := idempotency.Middleware(unitOfWork)
	route := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			policy, ok := routePolicies[r.Pattern]
			if !ok {
				httpx.WriteProblem(w, r, authz.ErrForbidden)
				return
			}
			handler := validate(next)
			if policy.idempotent {
				handler = idempotent(handler)
			}
			if policy.check != nil {
				handler = httpx.Guard(policy.check)(handler)
			}
			handler.ServeHTTP(w, r)
		})
	}
	strict := gen.NewStrictHandlerWithOptions(server, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  writeRequestInvalid,
		ResponseErrorHandlerFunc: httpx.WriteProblem,
	})
	return gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{
		Middlewares:      []gen.MiddlewareFunc{route},
		ErrorHandlerFunc: writeRequestInvalid,
	}), nil
}

// writeRequestInvalid trả 400 ErrRequestInvalid kèm mô tả lỗi kiểm hợp đồng (chỉ nói về request của chính client).
func writeRequestInvalid(w http.ResponseWriter, r *http.Request, err error) {
	problem := *ErrRequestInvalid
	problem.Details = []string{err.Error()}
	httpx.WriteProblem(w, r, &problem)
}

// optional đổi chuỗi rỗng thành nil (null trong JSON).
func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// valueOf đổi nil thành chuỗi rỗng (quy ước "không có" của app).
func valueOf(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// tokenResponse map cặp token của app sang hợp đồng.
func tokenResponse(pair command.TokenPair) gen.TokenResponse {
	return gen.TokenResponse{AccessToken: pair.AccessToken, AccessTokenExpiresAt: pair.AccessTokenExpiresAt, RefreshToken: pair.RefreshToken,
		RefreshTokenExpiresAt: pair.RefreshTokenExpiresAt, AuthMethods: pair.AuthMethods, MfaRequired: pair.MFARequired}
}

// GetOpenIdConfiguration cài GET /.well-known/openid-configuration.
func (server *Server) GetOpenIdConfiguration(ctx context.Context, _ gen.GetOpenIdConfigurationRequestObject) (gen.GetOpenIdConfigurationResponseObject, error) {
	configuration := server.handlers.GetOpenIDConfiguration.Handle(ctx)
	return gen.GetOpenIdConfiguration200JSONResponse{Issuer: configuration.Issuer, JwksUri: configuration.JWKSURI}, nil
}

// GetJwks cài GET /.well-known/jwks.json.
func (server *Server) GetJwks(ctx context.Context, _ gen.GetJwksRequestObject) (gen.GetJwksResponseObject, error) {
	keys := server.handlers.GetJWKS.Handle(ctx)
	response := gen.GetJwks200JSONResponse{Keys: make([]gen.JsonWebKey, 0, len(keys))}
	for _, key := range keys {
		response.Keys = append(response.Keys, gen.JsonWebKey{Kty: key.KeyType, Crv: key.Curve, Use: key.Use, Alg: key.Algorithm, Kid: key.KeyID,
			X: key.X, Y: key.Y})
	}
	return response, nil
}

// Register cài POST /auth/register.
func (server *Server) Register(ctx context.Context, request gen.RegisterRequestObject) (gen.RegisterResponseObject, error) {
	body := request.Body
	if err := server.handlers.Register.Handle(ctx, command.RegisterInput{Email: valueOf(body.Email), Username: valueOf(body.Username),
		Password: body.Password, IP: body.Ip}); err != nil {
		return nil, err
	}
	return gen.Register204Response{}, nil
}

// VerifyEmail cài POST /auth/email/verify.
func (server *Server) VerifyEmail(ctx context.Context, request gen.VerifyEmailRequestObject) (gen.VerifyEmailResponseObject, error) {
	body := request.Body
	if err := server.handlers.VerifyEmail.Handle(ctx, command.VerifyEmailInput{Email: valueOf(body.Email), Code: valueOf(body.Code),
		Token: valueOf(body.Token)}); err != nil {
		return nil, err
	}
	return gen.VerifyEmail204Response{}, nil
}

// ResendEmailVerification cài POST /auth/email/resend.
func (server *Server) ResendEmailVerification(ctx context.Context, request gen.ResendEmailVerificationRequestObject) (gen.ResendEmailVerificationResponseObject, error) {
	if err := server.handlers.ResendEmailVerification.Handle(ctx, command.EmailRequestInput{Email: request.Body.Email, IP: request.Body.Ip}); err != nil {
		return nil, err
	}
	return gen.ResendEmailVerification204Response{}, nil
}

// ForgotPassword cài POST /auth/password/forgot.
func (server *Server) ForgotPassword(ctx context.Context, request gen.ForgotPasswordRequestObject) (gen.ForgotPasswordResponseObject, error) {
	if err := server.handlers.ForgotPassword.Handle(ctx, command.EmailRequestInput{Email: request.Body.Email, IP: request.Body.Ip}); err != nil {
		return nil, err
	}
	return gen.ForgotPassword204Response{}, nil
}

// ResetPassword cài POST /auth/password/reset.
func (server *Server) ResetPassword(ctx context.Context, request gen.ResetPasswordRequestObject) (gen.ResetPasswordResponseObject, error) {
	if err := server.handlers.ResetPassword.Handle(ctx, command.ResetPasswordInput{Token: request.Body.Token, Password: request.Body.Password}); err != nil {
		return nil, err
	}
	return gen.ResetPassword204Response{}, nil
}

// Login cài POST /auth/login.
func (server *Server) Login(ctx context.Context, request gen.LoginRequestObject) (gen.LoginResponseObject, error) {
	pair, err := server.handlers.Login.Handle(ctx, command.LoginInput{Identifier: request.Body.Identifier, Password: request.Body.Password, IP: request.Body.Ip})
	if err != nil {
		return nil, err
	}
	return gen.Login200JSONResponse(tokenResponse(pair)), nil
}

// RefreshSession cài POST /auth/refresh.
func (server *Server) RefreshSession(ctx context.Context, request gen.RefreshSessionRequestObject) (gen.RefreshSessionResponseObject, error) {
	pair, err := server.handlers.RefreshSession.Handle(ctx, command.RefreshSessionInput{RefreshToken: request.Body.RefreshToken})
	if err != nil {
		return nil, err
	}
	return gen.RefreshSession200JSONResponse(tokenResponse(pair)), nil
}

// Logout cài POST /auth/logout.
func (server *Server) Logout(ctx context.Context, request gen.LogoutRequestObject) (gen.LogoutResponseObject, error) {
	if err := server.handlers.Logout.Handle(ctx, command.LogoutInput{RefreshToken: request.Body.RefreshToken}); err != nil {
		return nil, err
	}
	return gen.Logout204Response{}, nil
}

// SocialLogin cài POST /auth/social/login.
func (server *Server) SocialLogin(ctx context.Context, request gen.SocialLoginRequestObject) (gen.SocialLoginResponseObject, error) {
	body := request.Body
	pair, err := server.handlers.SocialLogin.Handle(ctx, command.SocialLoginInput{Provider: body.Provider, Code: body.Code, CodeVerifier: body.CodeVerifier,
		RedirectURI: body.RedirectUri})
	if err != nil {
		return nil, err
	}
	return gen.SocialLogin200JSONResponse(tokenResponse(pair)), nil
}

// RequestSocialLinkCode cài POST /auth/social/link/code.
func (server *Server) RequestSocialLinkCode(ctx context.Context, request gen.RequestSocialLinkCodeRequestObject) (gen.RequestSocialLinkCodeResponseObject, error) {
	if err := server.handlers.RequestSocialLinkCode.Handle(ctx, command.SocialLinkInput{LinkToken: request.Body.LinkToken}); err != nil {
		return nil, err
	}
	return gen.RequestSocialLinkCode204Response{}, nil
}

// VerifySocialLink cài POST /auth/social/link/verify.
func (server *Server) VerifySocialLink(ctx context.Context, request gen.VerifySocialLinkRequestObject) (gen.VerifySocialLinkResponseObject, error) {
	pair, err := server.handlers.VerifySocialLink.Handle(ctx, command.VerifySocialLinkInput{LinkToken: request.Body.LinkToken, Code: request.Body.Code})
	if err != nil {
		return nil, err
	}
	return gen.VerifySocialLink200JSONResponse(tokenResponse(pair)), nil
}

// LinkSocialLogin cài POST /auth/social/link.
func (server *Server) LinkSocialLogin(ctx context.Context, request gen.LinkSocialLoginRequestObject) (gen.LinkSocialLoginResponseObject, error) {
	if err := server.handlers.LinkSocialLogin.Handle(ctx, command.SocialLinkInput{LinkToken: request.Body.LinkToken}); err != nil {
		return nil, err
	}
	return gen.LinkSocialLogin204Response{}, nil
}

// UnlinkSocialLogin cài DELETE /auth/social/{provider}.
func (server *Server) UnlinkSocialLogin(ctx context.Context, request gen.UnlinkSocialLoginRequestObject) (gen.UnlinkSocialLoginResponseObject, error) {
	if err := server.handlers.UnlinkSocialLogin.Handle(ctx, command.UnlinkSocialLoginInput{Provider: request.Provider}); err != nil {
		return nil, err
	}
	return gen.UnlinkSocialLogin204Response{}, nil
}

// VerifyMfa cài POST /auth/mfa/verify.
func (server *Server) VerifyMfa(ctx context.Context, request gen.VerifyMfaRequestObject) (gen.VerifyMfaResponseObject, error) {
	pair, err := server.handlers.VerifyMFA.Handle(ctx, command.VerifyMFAInput{Code: request.Body.Code, RefreshToken: valueOf(request.Body.RefreshToken)})
	if err != nil {
		return nil, err
	}
	return gen.VerifyMfa200JSONResponse(tokenResponse(pair)), nil
}

// BeginMfaEnrollment cài POST /auth/mfa/enrollment.
func (server *Server) BeginMfaEnrollment(ctx context.Context, _ gen.BeginMfaEnrollmentRequestObject) (gen.BeginMfaEnrollmentResponseObject, error) {
	enrollment, err := server.handlers.BeginMFAEnrollment.Handle(ctx)
	if err != nil {
		return nil, err
	}
	return gen.BeginMfaEnrollment200JSONResponse{Secret: enrollment.Secret, OtpauthUri: enrollment.OtpauthURI}, nil
}

// ConfirmMfaEnrollment cài POST /auth/mfa/enrollment/confirm.
func (server *Server) ConfirmMfaEnrollment(ctx context.Context, request gen.ConfirmMfaEnrollmentRequestObject) (gen.ConfirmMfaEnrollmentResponseObject, error) {
	codes, err := server.handlers.ConfirmMFAEnrollment.Handle(ctx, command.ConfirmMFAEnrollmentInput{Code: request.Body.Code})
	if err != nil {
		return nil, err
	}
	return gen.ConfirmMfaEnrollment200JSONResponse(codes), nil
}

// DisableMfa cài POST /auth/mfa/disable.
func (server *Server) DisableMfa(ctx context.Context, _ gen.DisableMfaRequestObject) (gen.DisableMfaResponseObject, error) {
	if err := server.handlers.DisableMFA.Handle(ctx); err != nil {
		return nil, err
	}
	return gen.DisableMfa204Response{}, nil
}

// GrantAssignment cài POST /admin/accounts/{accountId}/assignments.
func (server *Server) GrantAssignment(ctx context.Context, request gen.GrantAssignmentRequestObject) (gen.GrantAssignmentResponseObject, error) {
	if err := server.handlers.GrantAssignment.Handle(ctx, command.AssignmentInput{AccountID: request.AccountId.String(), Role: request.Body.Role,
		Scope: request.Body.Scope}); err != nil {
		return nil, err
	}
	return gen.GrantAssignment204Response{}, nil
}

// RevokeAssignment cài DELETE /admin/accounts/{accountId}/assignments/{role}/{scope}.
func (server *Server) RevokeAssignment(ctx context.Context, request gen.RevokeAssignmentRequestObject) (gen.RevokeAssignmentResponseObject, error) {
	if err := server.handlers.RevokeAssignment.Handle(ctx, command.AssignmentInput{AccountID: request.AccountId.String(), Role: request.Role,
		Scope: request.Scope}); err != nil {
		return nil, err
	}
	return gen.RevokeAssignment204Response{}, nil
}

// GetMyPreferences cài GET /me/preferences.
func (server *Server) GetMyPreferences(ctx context.Context, _ gen.GetMyPreferencesRequestObject) (gen.GetMyPreferencesResponseObject, error) {
	preferences, err := server.handlers.GetMyPreferences.Handle(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetMyPreferences200JSONResponse{Locale: optional(preferences.Locale), TimeZone: preferences.TimeZone}, nil
}

// UpdateMyPreferences cài PUT /me/preferences.
func (server *Server) UpdateMyPreferences(ctx context.Context, request gen.UpdateMyPreferencesRequestObject) (gen.UpdateMyPreferencesResponseObject, error) {
	if err := server.handlers.UpdatePreferences.Handle(ctx, command.UpdatePreferencesInput{Locale: valueOf(request.Body.Locale), TimeZone: request.Body.TimeZone}); err != nil {
		return nil, err
	}
	return gen.UpdateMyPreferences204Response{}, nil
}

// GetMyProfile cài GET /me/profile.
func (server *Server) GetMyProfile(ctx context.Context, _ gen.GetMyProfileRequestObject) (gen.GetMyProfileResponseObject, error) {
	profile, err := server.handlers.GetMyProfile.Handle(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetMyProfile200JSONResponse{Kind: profile.Kind, Email: optional(profile.Email), Username: optional(profile.Username),
		EmailVerified: profile.EmailVerified, FullName: optional(profile.FullName), Phone: optional(profile.Phone)}, nil
}

// UpdateMyProfile cài PUT /me/profile.
func (server *Server) UpdateMyProfile(ctx context.Context, request gen.UpdateMyProfileRequestObject) (gen.UpdateMyProfileResponseObject, error) {
	if err := server.handlers.UpdateProfile.Handle(ctx, command.UpdateProfileInput{FullName: valueOf(request.Body.FullName),
		Phone: valueOf(request.Body.Phone)}); err != nil {
		return nil, err
	}
	return gen.UpdateMyProfile204Response{}, nil
}

// ListMyAddresses cài GET /me/addresses.
func (server *Server) ListMyAddresses(ctx context.Context, _ gen.ListMyAddressesRequestObject) (gen.ListMyAddressesResponseObject, error) {
	addresses, err := server.handlers.ListMyAddresses.Handle(ctx)
	if err != nil {
		return nil, err
	}
	response := make(gen.ListMyAddresses200JSONResponse, 0, len(addresses))
	for _, address := range addresses {
		response = append(response, addressResponse(address.ID, address.Fields, address.IsDefault))
	}
	return response, nil
}

// AddMyAddress cài POST /me/addresses.
func (server *Server) AddMyAddress(ctx context.Context, request gen.AddMyAddressRequestObject) (gen.AddMyAddressResponseObject, error) {
	added, err := server.handlers.AddressBook.Add(ctx, addressInput(*request.Body))
	if err != nil {
		return nil, err
	}
	return gen.AddMyAddress201JSONResponse(addressResponse(added.ID, added.Fields, added.IsDefault)), nil
}

// UpdateMyAddress cài PUT /me/addresses/{addressId}.
func (server *Server) UpdateMyAddress(ctx context.Context, request gen.UpdateMyAddressRequestObject) (gen.UpdateMyAddressResponseObject, error) {
	if err := server.handlers.AddressBook.Change(ctx, request.AddressId.String(), addressInput(*request.Body)); err != nil {
		return nil, err
	}
	return gen.UpdateMyAddress204Response{}, nil
}

// RemoveMyAddress cài DELETE /me/addresses/{addressId}.
func (server *Server) RemoveMyAddress(ctx context.Context, request gen.RemoveMyAddressRequestObject) (gen.RemoveMyAddressResponseObject, error) {
	if err := server.handlers.AddressBook.Remove(ctx, request.AddressId.String()); err != nil {
		return nil, err
	}
	return gen.RemoveMyAddress204Response{}, nil
}

// ChangePassword cài POST /auth/password/change.
func (server *Server) ChangePassword(ctx context.Context, request gen.ChangePasswordRequestObject) (gen.ChangePasswordResponseObject, error) {
	body := request.Body
	if err := server.handlers.ChangePassword.Handle(ctx, command.ChangePasswordInput{CurrentPassword: body.CurrentPassword,
		NewPassword: body.NewPassword, RefreshToken: body.RefreshToken}); err != nil {
		return nil, err
	}
	return gen.ChangePassword204Response{}, nil
}

// addressInput map thân request địa chỉ sang input của app.
func addressInput(body gen.AddressRequest) command.AddressInput {
	return command.AddressInput{IsDefault: body.IsDefault, Fields: domain.AddressFields{RecipientName: body.RecipientName, Phone: body.Phone,
		Line: body.Line, Ward: body.Ward, Province: body.Province}}
}

// addressResponse map địa chỉ sang hợp đồng.
func addressResponse(id string, fields domain.AddressFields, isDefault bool) gen.AddressDto {
	return gen.AddressDto{Id: id, RecipientName: fields.RecipientName, Phone: fields.Phone, Line: fields.Line, Ward: fields.Ward,
		Province: fields.Province, IsDefault: isDefault}
}
