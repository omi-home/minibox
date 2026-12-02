// Command identity chạy service identity (tài khoản, phiên, MFA, đăng nhập xã hội, phân quyền; composition root, spec §5.1):
// `--migrate` chạy migration bằng role migrator (MINIBOX_MIGRATOR_CONNECTION) rồi thoát; mặc định phục vụ HTTP API ở :8080 và
// chạy relay outbox (identity.AccountRegistered.v1) tới khi nhận SIGINT/SIGTERM.
//
// Cấu hình (biến môi trường, hoặc file Docker secret /run/secrets/<TÊN> khi biến trống): DATABASE_URL (role identity_app),
// RABBITMQ_URL, JWT_ISSUER (URL nội bộ của identity, giá trị iss), MINIBOX_ENVIRONMENT, MFA_ENCRYPTION_KEY (base64 32 byte; ở
// staging/production chỉ đọc từ Docker secret), EMAIL_PROVIDER (smtp mặc định | fake), EMAIL_SMTP_ADDRESS (mặc định
// localhost:1025 = Mailpit), EMAIL_FROM, AUTH_EMAIL_VERIFICATION_URL, AUTH_PASSWORD_RESET_URL, AUTH_PHONE_LOGIN (true/false),
// SOCIAL_GOOGLE_PROVIDER / SOCIAL_FACEBOOK_PROVIDER (google|facebook = thật, fake = dev/staging, trống = tắt) kèm
// SOCIAL_<GOOGLE|FACEBOOK>_CLIENT_ID và SOCIAL_<GOOGLE|FACEBOOK>_CLIENT_SECRET (secret). Production từ chối fake.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // cơ sở dữ liệu múi giờ IANA nhúng vào binary: kiểm múi giờ không phụ thuộc image

	"github.com/jackc/pgx/v5/pgxpool"

	"minibox/pkg/authn"
	"minibox/pkg/httpx"
	"minibox/pkg/migrate"
	"minibox/pkg/otelx"
	"minibox/pkg/outbox"
	"minibox/pkg/uow"
	"minibox/services/identity/database"
	"minibox/services/identity/internal/api"
	"minibox/services/identity/internal/app"
	"minibox/services/identity/internal/app/command"
	"minibox/services/identity/internal/app/query"
	"minibox/services/identity/internal/integrations/email"
	"minibox/services/identity/internal/integrations/security"
	"minibox/services/identity/internal/integrations/social"
	"minibox/services/identity/internal/store"
)

const (
	serviceName     = "identity"
	listenAddress   = ":8080"
	shutdownTimeout = 20 * time.Second
	secretDirectory = "/run/secrets"
)

func main() {
	if code, ok := migrate.RunIfRequested(os.Args[1:], serviceName, database.Scripts); ok {
		os.Exit(code)
	}
	if err := run(); err != nil {
		slog.Error("service dừng vì lỗi", "service", serviceName, "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	environment := strings.ToLower(os.Getenv("MINIBOX_ENVIRONMENT"))
	shutdownTracing, err := otelx.Setup(ctx, serviceName, environment)
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTracing(context.Background()) }()

	databaseURL, err := setting("DATABASE_URL")
	if err != nil {
		return err
	}
	rabbitURL, err := setting("RABBITMQ_URL")
	if err != nil {
		return err
	}
	issuer, err := setting("JWT_ISSUER")
	if err != nil {
		return err
	}
	dependencies, err := configure(environment, issuer)
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("kết nối database: %w", err)
	}
	defer pool.Close()
	verifier, err := authn.NewVerifierWithKeys(issuer, dependencies.keys)
	if err != nil {
		return err
	}
	apiHandler, err := newAPI(pool, dependencies, authn.Middleware(verifier))
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	httpx.Health(mux, map[string]httpx.ReadinessCheck{"database": pool.Ping})
	mux.Handle("/", apiHandler)
	server := &http.Server{Addr: listenAddress, Handler: httpx.Recover(otelx.HTTP(mux, serviceName)), ReadHeaderTimeout: 10 * time.Second}

	publisher := outbox.NewAMQPPublisher(rabbitURL)
	defer publisher.Close()
	go outbox.NewRelay(pool, publisher).Run(ctx)

	go func() {
		<-ctx.Done()
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = server.Shutdown(shutdownContext)
	}()
	slog.InfoContext(ctx, "service sẵn sàng", "service", serviceName, "address", listenAddress)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// dependencies là adapter ngoài DB mà newAPI ghép vào app; test thay email/provider/đồng hồ bằng bản giả.
type dependencies struct {
	issuer    string
	keys      *security.KeyRing
	protector app.SecretProtector
	mail      app.EmailSender
	links     app.EmailLinks
	providers []app.ExternalIdentityProvider
	features  command.LoginFeatures
	now       app.Clock
}

// configure đọc cấu hình ngoài DB của môi trường environment. Production từ chối email/provider fake (spec §7.3); staging và
// production chỉ nhận khoá MFA từ Docker secret (finding 173.63).
func configure(environment, issuer string) (dependencies, error) {
	production := environment == "production"
	deployed := production || environment == "staging"
	var encodedKey string
	var err error
	if deployed {
		encodedKey, err = secretFile("MFA_ENCRYPTION_KEY")
	} else {
		encodedKey, err = setting("MFA_ENCRYPTION_KEY")
	}
	if err != nil {
		return dependencies{}, err
	}
	key, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil {
		return dependencies{}, fmt.Errorf("MFA_ENCRYPTION_KEY không phải base64: %w", err)
	}
	protector, err := security.NewAESGCMProtector(key)
	if err != nil {
		return dependencies{}, err
	}
	var mail app.EmailSender
	switch provider := optionalSetting("EMAIL_PROVIDER", "smtp"); provider {
	case "smtp":
		if mail, err = email.NewSMTPSender(optionalSetting("EMAIL_SMTP_ADDRESS", "localhost:1025"),
			optionalSetting("EMAIL_FROM", "Minibox <no-reply@minibox.local>")); err != nil {
			return dependencies{}, err
		}
	case "fake":
		if production {
			return dependencies{}, errors.New("EMAIL_PROVIDER=fake bị cấm ở production (spec §7.3)")
		}
		mail = &email.FakeSender{}
	default:
		return dependencies{}, fmt.Errorf("EMAIL_PROVIDER không hỗ trợ: %s", provider)
	}
	providers, err := socialProviders(production)
	if err != nil {
		return dependencies{}, err
	}
	phoneLogin, _ := strconv.ParseBool(os.Getenv("AUTH_PHONE_LOGIN"))
	return dependencies{
		issuer: issuer, keys: security.NewKeyRing(issuer, security.DefaultKeyPeriod, time.Now), protector: protector, mail: mail,
		links: app.EmailLinks{
			VerifyEmailURL:   strings.TrimRight(optionalSetting("AUTH_EMAIL_VERIFICATION_URL", "http://localhost:3000/verify-email"), "?"),
			ResetPasswordURL: strings.TrimRight(optionalSetting("AUTH_PASSWORD_RESET_URL", "http://localhost:3000/reset-password"), "?"),
		},
		providers: providers, features: command.LoginFeatures{PhoneLogin: phoneLogin}, now: func() time.Time { return time.Now().UTC() },
	}, nil
}

// socialProviders dựng provider đăng nhập xã hội đang bật theo SOCIAL_<GOOGLE|FACEBOOK>_PROVIDER.
func socialProviders(production bool) ([]app.ExternalIdentityProvider, error) {
	var providers []app.ExternalIdentityProvider
	httpClient := social.NewHTTPClient()
	for _, name := range []string{"google", "facebook"} {
		prefix := "SOCIAL_" + strings.ToUpper(name)
		switch provider := os.Getenv(prefix + "_PROVIDER"); provider {
		case "":
		case "fake":
			if production {
				return nil, fmt.Errorf("%s_PROVIDER=fake bị cấm ở production (spec §7.3)", prefix)
			}
			providers = append(providers, social.NewFake(name))
		case name:
			clientID, err := setting(prefix + "_CLIENT_ID")
			if err != nil {
				return nil, err
			}
			clientSecret, err := setting(prefix + "_CLIENT_SECRET")
			if err != nil {
				return nil, err
			}
			if name == "google" {
				providers = append(providers, social.NewGoogle(httpClient, clientID, clientSecret))
			} else {
				providers = append(providers, social.NewFacebook(httpClient, clientID, clientSecret))
			}
		default:
			return nil, fmt.Errorf("%s_PROVIDER không hỗ trợ: %s", prefix, provider)
		}
	}
	return providers, nil
}

// newAPI ghép port → app → api trên pool (role identity_app); authenticate ghi người gọi vào ctx (authn.Middleware với key ring ở
// production, cũng dùng trong test) và chạy trước luật của từng route.
func newAPI(pool *pgxpool.Pool, dependencies dependencies, authenticate func(http.Handler) http.Handler) (http.Handler, error) {
	unitOfWork := uow.New(pool)
	reader := store.NewReader(pool)
	accounts, throttles, tokens, roles := store.AccountRepository{}, store.LoginThrottleRepository{}, store.RefreshTokenRepository{}, store.RoleRepository{}
	events := store.OutboxPublisher{}
	hasher := security.Argon2idHasher{}
	now := dependencies.now
	keys, mail, links, protector := dependencies.keys, dependencies.mail, dependencies.links, dependencies.protector
	server := api.NewServer(api.Handlers{
		Register:                command.NewRegister(unitOfWork, accounts, throttles, hasher, mail, links, events, now),
		VerifyEmail:             command.NewVerifyEmail(unitOfWork, accounts, now),
		ResendEmailVerification: command.NewResendEmailVerification(unitOfWork, accounts, throttles, mail, links, now),
		ForgotPassword:          command.NewForgotPassword(unitOfWork, accounts, throttles, mail, links, now),
		ResetPassword:           command.NewResetPassword(unitOfWork, accounts, tokens, hasher, now),
		Login:                   command.NewLogin(unitOfWork, accounts, throttles, tokens, roles, hasher, keys, dependencies.features, now),
		RefreshSession:          command.NewRefreshSession(unitOfWork, accounts, tokens, roles, keys, now),
		Logout:                  command.NewLogout(unitOfWork, accounts, tokens, now),
		BeginMFAEnrollment:      command.NewBeginMFAEnrollment(unitOfWork, accounts, protector),
		ConfirmMFAEnrollment:    command.NewConfirmMFAEnrollment(unitOfWork, accounts, throttles, protector, now),
		VerifyMFA:               command.NewVerifyMFA(unitOfWork, accounts, throttles, tokens, roles, protector, keys, now),
		DisableMFA:              command.NewDisableMFA(unitOfWork, accounts),
		SocialLogin:             command.NewSocialLogin(unitOfWork, accounts, tokens, roles, keys, dependencies.providers, events, now),
		RequestSocialLinkCode:   command.NewRequestSocialLinkCode(unitOfWork, accounts, mail, now),
		VerifySocialLink:        command.NewVerifySocialLink(unitOfWork, accounts, tokens, roles, keys, now),
		LinkSocialLogin:         command.NewLinkSocialLogin(unitOfWork, accounts, now),
		UnlinkSocialLogin:       command.NewUnlinkSocialLogin(unitOfWork, accounts, now),
		GrantAssignment:         command.NewGrantAssignment(unitOfWork, accounts, roles),
		RevokeAssignment:        command.NewRevokeAssignment(unitOfWork, accounts, roles),
		UpdatePreferences:       command.NewUpdatePreferences(unitOfWork, accounts),
		GetMyPreferences:        query.NewGetMyPreferences(reader),
		UpdateProfile:           command.NewUpdateProfile(unitOfWork, accounts),
		GetMyProfile:            query.NewGetMyProfile(reader),
		AddressBook:             command.NewAddressBook(unitOfWork, accounts, store.AddressRepository{}),
		ListMyAddresses:         query.NewListMyAddresses(reader),
		ChangePassword:          command.NewChangePassword(unitOfWork, accounts, throttles, tokens, hasher, now),
		GetJWKS:                 query.NewGetJWKS(keys),
		GetOpenIDConfiguration:  query.NewGetOpenIDConfiguration(dependencies.issuer),
	})
	handler, err := server.Handler(unitOfWork)
	if err != nil {
		return nil, err
	}
	return authenticate(handler), nil
}

// setting đọc cấu hình name từ biến môi trường, trống thì từ file Docker secret /run/secrets/<name>; thiếu cả hai là lỗi.
// ponytail: mỗi service chép hàm này; tách vào pkg khi cấu hình phức tạp hơn chuỗi.
func setting(name string) (string, error) {
	if value := os.Getenv(name); value != "" {
		return value, nil
	}
	return secretFile(name)
}

// secretFile đọc cấu hình name chỉ từ file Docker secret (không nhận biến môi trường: lộ qua docker inspect, /proc).
func secretFile(name string) (string, error) {
	content, err := os.ReadFile(filepath.Join(secretDirectory, name))
	if err != nil {
		return "", fmt.Errorf("thiếu cấu hình %s (/run/secrets/%s)", name, name)
	}
	return strings.TrimSpace(string(content)), nil
}

// optionalSetting đọc cấu hình name (biến môi trường hoặc secret), thiếu thì dùng fallback.
func optionalSetting(name, fallback string) string {
	if value, err := setting(name); err == nil && value != "" {
		return value
	}
	return fallback
}
