// Package api là tầng HTTP mỏng của service sample: cài interface sinh từ contracts/openapi (gen), mỗi handler map
// request → input → gọi app → map output; lỗi trả về được httpx ánh xạ sang RFC 9457. Không import store (spec §5.1).
package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/google/uuid"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"minibox/pkg/apperr"
	"minibox/pkg/authz"
	"minibox/pkg/httpx"
	"minibox/pkg/idempotency"
	"minibox/pkg/uow"
	"minibox/templates/service/internal/api/gen"
	"minibox/templates/service/internal/app"
	"minibox/templates/service/internal/app/command"
	"minibox/templates/service/internal/app/query"
)

// ErrRequestInvalid là lỗi khi request lệch hợp đồng OpenAPI (thiếu trường, sai kiểu, JSON hỏng).
var ErrRequestInvalid = apperr.New(apperr.Validation, "request.invalid", "Request không đúng hợp đồng API.")

// routePermissions khai quyền của từng route (mẫu ServeMux "METHOD /path"). Route không có trong bảng bị chặn 403
// (fail-closed); TestMoiRouteCoQuyen bắt route mới quên khai.
var routePermissions = map[string]string{
	"POST /samples":          app.PermissionWrite,
	"GET /samples/{id}":      app.PermissionRead,
	"PUT /samples/{id}/name": app.PermissionWrite,
}

// Server cài gen.StrictServerInterface bằng các handler của app.
type Server struct {
	createSample *command.CreateSample
	renameSample *command.RenameSample
	getSample    *query.GetSample
}

// NewServer ghép Server từ handler app (gọi ở cmd/<svc>).
func NewServer(createSample *command.CreateSample, renameSample *command.RenameSample, getSample *query.GetSample) *Server {
	return &Server{createSample: createSample, renameSample: renameSample, getSample: getSample}
}

// Handler trả http.Handler của API. Mỗi route chạy theo thứ tự cố định: httpx.Guard(authz.Permission(quyền của route))
// → validate request theo OpenAPI → idempotency.Middleware (route ghi, cùng unitOfWork với handler) → handler.
// Recover, OpenTelemetry và authn bọc ngoài ở cmd/<svc>.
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
			permission, ok := routePermissions[r.Pattern]
			if !ok {
				httpx.WriteProblem(w, r, authz.ErrForbidden)
				return
			}
			handler := validate(next)
			if r.Method != http.MethodGet {
				handler = idempotent(handler)
			}
			httpx.Guard(authz.Permission(permission))(handler).ServeHTTP(w, r)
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

// CreateSample cài POST /samples.
func (server *Server) CreateSample(ctx context.Context, request gen.CreateSampleRequestObject) (gen.CreateSampleResponseObject, error) {
	output, err := server.createSample.Handle(ctx, command.CreateSampleInput{Name: request.Body.Name})
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(output.ID)
	if err != nil {
		return nil, fmt.Errorf("api: id sample: %w", err)
	}
	return gen.CreateSample201JSONResponse{Id: id}, nil
}

// GetSample cài GET /samples/{id}.
func (server *Server) GetSample(ctx context.Context, request gen.GetSampleRequestObject) (gen.GetSampleResponseObject, error) {
	sample, err := server.getSample.Handle(ctx, query.GetSampleInput{ID: request.Id.String()})
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(sample.ID)
	if err != nil {
		return nil, fmt.Errorf("api: id sample: %w", err)
	}
	return gen.GetSample200JSONResponse{Id: id, Name: sample.Name, Version: sample.Version}, nil
}

// RenameSample cài PUT /samples/{id}/name.
func (server *Server) RenameSample(ctx context.Context, request gen.RenameSampleRequestObject) (gen.RenameSampleResponseObject, error) {
	err := server.renameSample.Handle(ctx, command.RenameSampleInput{ID: request.Id.String(), Name: request.Body.Name, Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.RenameSample204Response{}, nil
}
