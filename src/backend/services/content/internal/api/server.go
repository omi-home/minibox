// Package api là tầng HTTP mỏng của service content: cài interface sinh từ contracts/openapi (gen), mỗi handler map
// request → input → gọi app → map output; lỗi trả về được httpx ánh xạ sang RFC 9457. Không import store (spec §5.1).
package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/google/uuid"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	"minibox/pkg/apperr"
	"minibox/pkg/authz"
	"minibox/pkg/httpx"
	"minibox/pkg/idempotency"
	"minibox/pkg/uow"
	"minibox/services/content/internal/api/gen"
	"minibox/services/content/internal/app"
	"minibox/services/content/internal/app/command"
	"minibox/services/content/internal/app/query"
)

// ErrRequestInvalid là lỗi khi request lệch hợp đồng OpenAPI (thiếu trường, sai kiểu, JSON hỏng).
var ErrRequestInvalid = apperr.New(apperr.Validation, "request.invalid", "Request không đúng hợp đồng API.")

// public đánh dấu route công khai trong routePermissions: không đòi đăng nhập.
const public = ""

// routePermissions khai quyền của từng route (mẫu ServeMux "METHOD /path"). Route không có trong bảng bị chặn 403
// (fail-closed); TestMoiRouteCoQuyen bắt route mới quên khai.
var routePermissions = map[string]string{
	"GET /media":                      public,
	"POST /admin/media":               app.PermissionMediaManage,
	"POST /admin/media/{id}/complete": app.PermissionMediaManage,
	"GET /admin/media/{id}":           app.PermissionMediaManage,
}

// Server cài gen.StrictServerInterface bằng các handler của app.
type Server struct {
	mediaCommands *command.Media
	mediaQueries  *query.Media
}

// NewServer ghép Server từ handler app (gọi ở cmd/content).
func NewServer(mediaCommands *command.Media, mediaQueries *query.Media) *Server {
	return &Server{mediaCommands: mediaCommands, mediaQueries: mediaQueries}
}

// Handler trả http.Handler của API. Mỗi route chạy theo thứ tự cố định: httpx.Guard(authz.Permission(quyền của route))
// → idempotency.Middleware (route khai header Idempotency-Key trong spec; cùng unitOfWork với handler) → validate request
// theo OpenAPI → handler. Recover, OpenTelemetry và authn bọc ngoài ở cmd/content. Middleware từng route dựng một lần ở đây.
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
		routes := make(map[string]http.Handler, len(routePermissions))
		for pattern, permission := range routePermissions {
			handler := validate(next)
			if requiresIdempotencyKey(spec, pattern) {
				handler = idempotent(handler)
			}
			if permission != public {
				handler = httpx.Guard(authz.Permission(permission))(handler)
			}
			routes[pattern] = handler
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handler, ok := routes[r.Pattern]
			if !ok {
				httpx.WriteProblem(w, r, authz.ErrForbidden)
				return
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

// requiresIdempotencyKey báo operation của pattern ("METHOD /path") khai header Idempotency-Key trong spec.
func requiresIdempotencyKey(spec *openapi3.T, pattern string) bool {
	method, path, _ := strings.Cut(pattern, " ")
	item := spec.Paths.Value(path)
	if item == nil || item.GetOperation(method) == nil {
		return false
	}
	return slices.ContainsFunc(item.GetOperation(method).Parameters, func(parameter *openapi3.ParameterRef) bool {
		return parameter.Value != nil && parameter.Value.In == openapi3.ParameterInHeader && parameter.Value.Name == idempotency.HeaderName
	})
}

// writeRequestInvalid trả 400 ErrRequestInvalid kèm mô tả lỗi kiểm hợp đồng (chỉ nói về request của chính client).
func writeRequestInvalid(w http.ResponseWriter, r *http.Request, err error) {
	problem := *ErrRequestInvalid
	problem.Details = []string{err.Error()}
	httpx.WriteProblem(w, r, &problem)
}

// RequestMediaUpload cài POST /admin/media.
func (server *Server) RequestMediaUpload(ctx context.Context, request gen.RequestMediaUploadRequestObject) (gen.RequestMediaUploadResponseObject, error) {
	ticket, err := server.mediaCommands.RequestUpload(ctx, command.RequestMediaUploadInput{FileName: request.Body.FileName,
		ContentType: request.Body.ContentType, Size: request.Body.Size})
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(ticket.ID)
	if err != nil {
		return nil, fmt.Errorf("api: id ảnh: %w", err)
	}
	return gen.RequestMediaUpload200JSONResponse{Id: id, Url: ticket.URL, ContentType: ticket.ContentType, ExpiresAt: ticket.ExpiresAt}, nil
}

// CompleteMediaUpload cài POST /admin/media/{id}/complete.
func (server *Server) CompleteMediaUpload(ctx context.Context, request gen.CompleteMediaUploadRequestObject) (gen.CompleteMediaUploadResponseObject, error) {
	if err := server.mediaCommands.CompleteUpload(ctx, request.Id.String()); err != nil {
		return nil, err
	}
	return gen.CompleteMediaUpload204Response{}, nil
}

// ListPublicMedia cài GET /media.
func (server *Server) ListPublicMedia(ctx context.Context, request gen.ListPublicMediaRequestObject) (gen.ListPublicMediaResponseObject, error) {
	ids := make([]string, 0, len(request.Params.Ids))
	for _, id := range request.Params.Ids {
		ids = append(ids, id.String())
	}
	images, err := server.mediaQueries.Public(ctx, ids)
	if err != nil {
		return nil, err
	}
	response := make(gen.ListPublicMedia200JSONResponse, 0, len(images))
	for _, image := range images {
		id, err := uuid.Parse(image.ID)
		if err != nil {
			return nil, fmt.Errorf("api: id ảnh: %w", err)
		}
		renditions := make([]gen.MediaRenditionView, 0, len(image.Renditions))
		for _, rendition := range image.Renditions {
			renditions = append(renditions, gen.MediaRenditionView{Width: rendition.Width, Height: rendition.Height, Format: rendition.Format,
				Path: rendition.Path, Size: rendition.Size})
		}
		response = append(response, gen.PublicMediaView{Id: id, Width: image.Width, Height: image.Height, Renditions: renditions})
	}
	return response, nil
}

// GetMediaImage cài GET /admin/media/{id}.
func (server *Server) GetMediaImage(ctx context.Context, request gen.GetMediaImageRequestObject) (gen.GetMediaImageResponseObject, error) {
	image, err := server.mediaQueries.Get(ctx, request.Id.String())
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(image.ID)
	if err != nil {
		return nil, fmt.Errorf("api: id ảnh: %w", err)
	}
	renditions := make([]gen.MediaRenditionView, 0, len(image.Renditions))
	for _, rendition := range image.Renditions {
		renditions = append(renditions, gen.MediaRenditionView{Width: rendition.Width, Height: rendition.Height, Format: rendition.Format,
			Path: rendition.Path, Size: rendition.Size})
	}
	return gen.GetMediaImage200JSONResponse{Id: id, FileName: image.FileName, Status: image.Status, RejectReason: image.RejectReason,
		Width: image.Width, Height: image.Height, Renditions: renditions}, nil
}
