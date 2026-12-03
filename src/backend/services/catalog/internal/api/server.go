// Package api là tầng HTTP mỏng của service catalog: cài interface sinh từ contracts/openapi/catalog.yaml (gen), mỗi handler
// map request → input → gọi app → map output; lỗi trả về được httpx ánh xạ sang RFC 9457. Không import store (spec §5.1).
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
	"minibox/services/catalog/internal/api/gen"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/app/command"
	"minibox/services/catalog/internal/app/query"
	"minibox/services/catalog/internal/domain"
)

// ErrRequestInvalid là lỗi khi request lệch hợp đồng OpenAPI (thiếu trường, sai kiểu, JSON hỏng).
var ErrRequestInvalid = apperr.New(apperr.Validation, "request.invalid", "Request không đúng hợp đồng API.")

// public đánh dấu route công khai trong routePermissions: không đòi đăng nhập.
const public = ""

// routePermissions khai quyền của từng route (mẫu ServeMux "METHOD /path"); public = công khai. Route không có trong bảng
// bị chặn 403 (fail-closed); TestMoiRouteCoQuyen bắt route mới quên khai.
var routePermissions = map[string]string{
	"GET /categories":                                       public,
	"GET /collections":                                      public,
	"GET /tags":                                             public,
	"GET /admin/categories":                                 app.PermissionCategoryManage,
	"POST /admin/categories":                                app.PermissionCategoryManage,
	"PUT /admin/categories/{id}":                            app.PermissionCategoryManage,
	"DELETE /admin/categories/{id}":                         app.PermissionCategoryManage,
	"PUT /admin/categories/{id}/parent":                     app.PermissionCategoryManage,
	"GET /admin/collections":                                app.PermissionCollectionManage,
	"POST /admin/collections":                               app.PermissionCollectionManage,
	"PUT /admin/collections/{id}":                           app.PermissionCollectionManage,
	"DELETE /admin/collections/{id}":                        app.PermissionCollectionManage,
	"GET /admin/tags":                                       app.PermissionCollectionManage,
	"POST /admin/tags":                                      app.PermissionCollectionManage,
	"PUT /admin/tags/{id}":                                  app.PermissionCollectionManage,
	"DELETE /admin/tags/{id}":                               app.PermissionCollectionManage,
	"GET /admin/product-types":                              app.PermissionAttributeManage,
	"POST /admin/product-types":                             app.PermissionAttributeManage,
	"PUT /admin/product-types/{id}":                         app.PermissionAttributeManage,
	"DELETE /admin/product-types/{id}":                      app.PermissionAttributeManage,
	"PUT /admin/product-types/{id}/safety":                  app.PermissionAttributeManage,
	"GET /variants/prices":                                  public,
	"GET /variants/{variantId}/supply":                      public,
	"GET /products/{slug}":                                  public,
	"GET /products/{id}/safety":                             public,
	"GET /search":                                           public,
	"GET /search/facets":                                    public,
	"GET /slug-redirects/{kind}/{slug}":                     public,
	"GET /slugs/{kind}":                                     public,
	"POST /admin/products":                                  app.PermissionProductManage,
	"GET /admin/products/{id}":                              app.PermissionProductManage,
	"PUT /admin/products/{id}":                              app.PermissionProductManage,
	"PUT /admin/products/{id}/collections":                  app.PermissionCollectionManage,
	"PUT /admin/products/{id}/tags":                         app.PermissionCollectionManage,
	"POST /admin/products/{id}/variants":                    app.PermissionProductManage,
	"PUT /admin/products/{id}/variants/{variantId}":         app.PermissionProductManage,
	"PUT /admin/products/{id}/variants/{variantId}/active":  app.PermissionProductManage,
	"GET /admin/products/{id}/variants/{variantId}/barcode": app.PermissionProductManage,
	"PUT /admin/products/{id}/variants/{variantId}/price":   app.PermissionPriceWrite,
	"GET /admin/products/{id}/variants/{variantId}/prices":  app.PermissionPriceWrite,
	"GET /admin/products/{id}/variants/{variantId}/cost":    app.PermissionPriceWrite,
	"PUT /admin/products/{id}/variants/{variantId}/cost":    app.PermissionPriceWrite,
	"GET /admin/products/{id}/status-history":               app.PermissionProductManage,
	"POST /admin/products/{id}/submit":                      app.PermissionProductSubmit,
	"POST /admin/products/{id}/review":                      app.PermissionProductApprove,
	"POST /admin/products/review-batch":                     app.PermissionProductApprove,
	"GET /admin/products/{id}/revision":                     app.PermissionProductManage,
	"POST /admin/products/{id}/revision/submit":             app.PermissionProductSubmit,
	"POST /admin/products/{id}/revision/review":             app.PermissionProductApprove,
	"GET /admin/products/{id}/safety":                       app.PermissionProductManage,
	"PUT /admin/products/{id}/safety":                       app.PermissionProductManage,
	"GET /admin/products/{id}/media":                        app.PermissionProductManage,
	"PUT /admin/products/{id}/media":                        app.PermissionProductManage,
	"PUT /admin/products/{id}/previews":                     app.PermissionProductManage,
	"POST /admin/uploads":                                   app.PermissionFileManage,
	"POST /admin/uploads/{id}/complete":                     app.PermissionFileManage,
	"GET /admin/uploads/{id}":                               app.PermissionFileManage,
	"GET /admin/products/{id}/files":                        app.PermissionFileManage,
	"POST /admin/products/{id}/files":                       app.PermissionFileManage,
	"POST /admin/files/{id}/versions":                       app.PermissionFileManage,
	"PUT /admin/files/{id}/rights":                          app.PermissionFileManage,
}

// Handlers là các handler app mà Server gọi (ghép ở cmd/catalog).
type Handlers struct {
	CategoryCommands    *command.Categories
	TaxonCommands       *command.Taxa
	ProductTypeCommands *command.ProductTypes
	ProductCommands     *command.Products
	UploadCommands      *command.Uploads
	DigitalFileCommands *command.DigitalFiles
	GalleryCommands     *command.Galleries
	CategoryQueries     *query.Categories
	TaxonQueries        *query.Taxa
	ProductTypeQueries  *query.ProductTypes
	ProductQueries      *query.Products
	FileQueries         *query.Files
	GalleryQueries      *query.Galleries
	StorefrontQueries   *query.Storefront
}

// Server cài gen.StrictServerInterface bằng các handler của app.
type Server struct {
	handlers Handlers
}

// NewServer ghép Server từ handler app (gọi ở cmd/catalog).
func NewServer(handlers Handlers) *Server {
	return &Server{handlers: handlers}
}

// Handler trả http.Handler của API. Mỗi route chạy theo thứ tự cố định: httpx.Guard(authz.Permission(quyền của route), bỏ
// qua với route công khai) → idempotency.Middleware (route khai header Idempotency-Key trong spec, tức POST tạo mới; cùng
// unitOfWork với handler; route sửa/chuyển trạng thái dựa vào version) → validate request theo OpenAPI → handler. Recover, OpenTelemetry và authn bọc ngoài ở cmd/catalog.
// Middleware của từng route dựng một lần ở đây, không dựng lại mỗi request (finding 595.36).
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

// ---- Chuyển đổi gen ↔ app/domain ----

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

// localeOrDefault trả locale của query, vắng thì domain.DefaultLocale.
func localeOrDefault(locale *string) string {
	if locale == nil {
		return domain.DefaultLocale
	}
	return *locale
}

// idOf đổi uuid tuỳ chọn thành chuỗi (nil = rỗng).
func idOf(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

// parseID đổi id chuỗi do app trả thành uuid của gen.
func parseID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("api: id %q: %w", id, err)
	}
	return parsed, nil
}

// optionalID đổi id chuỗi (rỗng = không có) thành uuid tuỳ chọn của gen.
func optionalID(id string) (*uuid.UUID, error) {
	if id == "" {
		return nil, nil
	}
	parsed, err := parseID(id)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

type translationDto interface {
	gen.CategoryTranslationDto | gen.TaxonTranslationDto
}

// toTranslations đổi bản dịch của request sang domain.
func toTranslations[Dto translationDto](items []Dto) []domain.Translation {
	translations := make([]domain.Translation, 0, len(items))
	for _, item := range items {
		text := gen.CategoryTranslationDto(item)
		translations = append(translations, domain.Translation{Locale: text.Locale, Name: text.Name, Description: valueOf(text.Description), Slug: text.Slug})
	}
	return translations
}

func fromCategoryTranslations(translations []domain.Translation) []gen.CategoryTranslationDto {
	items := make([]gen.CategoryTranslationDto, 0, len(translations))
	for _, text := range translations {
		items = append(items, gen.CategoryTranslationDto{Locale: text.Locale, Name: text.Name, Description: optional(text.Description), Slug: text.Slug})
	}
	return items
}

func fromTaxonTranslations(translations []domain.Translation) []gen.TaxonTranslationDto {
	items := make([]gen.TaxonTranslationDto, 0, len(translations))
	for _, text := range translations {
		items = append(items, gen.TaxonTranslationDto{Locale: text.Locale, Name: text.Name, Description: optional(text.Description), Slug: text.Slug})
	}
	return items
}

func toLabels(items []gen.LabelDto) []domain.Label {
	labels := make([]domain.Label, 0, len(items))
	for _, item := range items {
		labels = append(labels, domain.Label{Locale: item.Locale, Label: item.Label})
	}
	return labels
}

func fromLabels(labels []domain.Label) []gen.LabelDto {
	items := make([]gen.LabelDto, 0, len(labels))
	for _, label := range labels {
		items = append(items, gen.LabelDto{Locale: label.Locale, Label: label.Label})
	}
	return items
}

func toAttributeSpecs(items []gen.AttributeDto) []domain.AttributeSpec {
	specs := make([]domain.AttributeSpec, 0, len(items))
	for _, item := range items {
		values := make([]domain.AttributeValueSpec, 0, len(item.Values))
		for _, value := range item.Values {
			values = append(values, domain.AttributeValueSpec{Code: value.Code, Labels: toLabels(value.Labels)})
		}
		specs = append(specs, domain.AttributeSpec{Code: item.Code, DataType: item.DataType, Unit: valueOf(item.Unit), Required: item.Required,
			Variant: item.Variant, Labels: toLabels(item.Labels), Values: values})
	}
	return specs
}

func toLocalizedTexts(items []gen.LocalizedTextDto) []domain.LocalizedText {
	texts := make([]domain.LocalizedText, 0, len(items))
	for _, item := range items {
		texts = append(texts, domain.LocalizedText{Locale: item.Locale, Text: item.Text})
	}
	return texts
}

// ---- Danh mục ----

// GetCategoryTree cài GET /categories.
func (server *Server) GetCategoryTree(ctx context.Context, request gen.GetCategoryTreeRequestObject) (gen.GetCategoryTreeResponseObject, error) {
	tree, err := server.handlers.CategoryQueries.Tree(ctx, localeOrDefault(request.Params.Locale))
	if err != nil {
		return nil, err
	}
	nodes, err := categoryTreeNodes(tree)
	if err != nil {
		return nil, err
	}
	return gen.GetCategoryTree200JSONResponse(nodes), nil
}

func categoryTreeNodes(tree []query.CategoryTreeNode) ([]gen.CategoryTreeNode, error) {
	nodes := make([]gen.CategoryTreeNode, 0, len(tree))
	for _, node := range tree {
		id, err := parseID(node.ID)
		if err != nil {
			return nil, err
		}
		children, err := categoryTreeNodes(node.Children)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, gen.CategoryTreeNode{Id: id, Locale: node.Text.Locale, Name: node.Text.Name, Description: optional(node.Text.Description),
			Slug: node.Text.Slug, Children: children})
	}
	return nodes, nil
}

// ListCategoryTree cài GET /admin/categories.
func (server *Server) ListCategoryTree(ctx context.Context, _ gen.ListCategoryTreeRequestObject) (gen.ListCategoryTreeResponseObject, error) {
	tree, err := server.handlers.CategoryQueries.AdminTree(ctx)
	if err != nil {
		return nil, err
	}
	nodes, err := categoryAdminNodes(tree)
	if err != nil {
		return nil, err
	}
	return gen.ListCategoryTree200JSONResponse(nodes), nil
}

func categoryAdminNodes(tree []query.CategoryAdminNode) ([]gen.CategoryAdminNode, error) {
	nodes := make([]gen.CategoryAdminNode, 0, len(tree))
	for _, node := range tree {
		id, err := parseID(node.ID)
		if err != nil {
			return nil, err
		}
		parentID, err := optionalID(node.ParentID)
		if err != nil {
			return nil, err
		}
		children, err := categoryAdminNodes(node.Children)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, gen.CategoryAdminNode{Id: id, ParentId: parentID, SortOrder: node.SortOrder, Archived: node.Archived, Version: node.Version,
			Translations: fromCategoryTranslations(node.Translations), Children: children})
	}
	return nodes, nil
}

// CreateCategory cài POST /admin/categories.
func (server *Server) CreateCategory(ctx context.Context, request gen.CreateCategoryRequestObject) (gen.CreateCategoryResponseObject, error) {
	id, err := server.handlers.CategoryCommands.Create(ctx, command.CreateCategoryInput{ParentID: idOf(request.Body.ParentId), SortOrder: request.Body.SortOrder,
		Translations: toTranslations(request.Body.Translations)})
	if err != nil {
		return nil, err
	}
	return gen.CreateCategory200JSONResponse{CreatedIdJSONResponse: gen.CreatedIdJSONResponse(id)}, nil
}

// UpdateCategory cài PUT /admin/categories/{id}.
func (server *Server) UpdateCategory(ctx context.Context, request gen.UpdateCategoryRequestObject) (gen.UpdateCategoryResponseObject, error) {
	err := server.handlers.CategoryCommands.Update(ctx, command.UpdateCategoryInput{ID: request.Id.String(), SortOrder: request.Body.SortOrder,
		Translations: toTranslations(request.Body.Translations), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.UpdateCategory204Response{}, nil
}

// MoveCategory cài PUT /admin/categories/{id}/parent.
func (server *Server) MoveCategory(ctx context.Context, request gen.MoveCategoryRequestObject) (gen.MoveCategoryResponseObject, error) {
	err := server.handlers.CategoryCommands.Move(ctx, command.MoveCategoryInput{ID: request.Id.String(), ParentID: idOf(request.Body.ParentId), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.MoveCategory204Response{}, nil
}

// ArchiveCategory cài DELETE /admin/categories/{id}.
func (server *Server) ArchiveCategory(ctx context.Context, request gen.ArchiveCategoryRequestObject) (gen.ArchiveCategoryResponseObject, error) {
	if err := server.handlers.CategoryCommands.Archive(ctx, command.ArchiveCategoryInput{ID: request.Id.String(), Version: request.Params.Version}); err != nil {
		return nil, err
	}
	return gen.ArchiveCategory204Response{}, nil
}

// ---- Bộ sưu tập và thẻ: hai bộ route cùng handler theo loại ----

func (server *Server) publicTaxa(ctx context.Context, kind string, locale *string) (gen.TaxonViewsJSONResponse, error) {
	views, err := server.handlers.TaxonQueries.Public(ctx, kind, localeOrDefault(locale))
	if err != nil {
		return nil, err
	}
	response := make(gen.TaxonViewsJSONResponse, 0, len(views))
	for _, view := range views {
		id, err := parseID(view.ID)
		if err != nil {
			return nil, err
		}
		response = append(response, gen.TaxonView{Id: id, Locale: view.Text.Locale, Name: view.Text.Name, Description: optional(view.Text.Description), Slug: view.Text.Slug})
	}
	return response, nil
}

func (server *Server) adminTaxa(ctx context.Context, kind string) (gen.TaxonAdminRowsJSONResponse, error) {
	rows, err := server.handlers.TaxonQueries.Admin(ctx, kind)
	if err != nil {
		return nil, err
	}
	response := make(gen.TaxonAdminRowsJSONResponse, 0, len(rows))
	for _, row := range rows {
		id, err := parseID(row.ID)
		if err != nil {
			return nil, err
		}
		response = append(response, gen.TaxonAdminRow{Id: id, SortOrder: row.SortOrder, Archived: row.Archived, Version: row.Version,
			Translations: fromTaxonTranslations(row.Translations)})
	}
	return response, nil
}

func (server *Server) createTaxon(ctx context.Context, kind string, body *gen.CreateTaxonRequest) (gen.CreatedIdJSONResponse, error) {
	id, err := server.handlers.TaxonCommands.Create(ctx, command.CreateTaxonInput{Kind: kind, SortOrder: body.SortOrder, Translations: toTranslations(body.Translations)})
	return gen.CreatedIdJSONResponse(id), err
}

func (server *Server) updateTaxon(ctx context.Context, kind string, id uuid.UUID, body *gen.UpdateTaxonRequest) error {
	return server.handlers.TaxonCommands.Update(ctx, command.UpdateTaxonInput{Kind: kind, ID: id.String(), SortOrder: body.SortOrder,
		Translations: toTranslations(body.Translations), Version: body.Version})
}

func (server *Server) archiveTaxon(ctx context.Context, kind string, id uuid.UUID, version int64) error {
	return server.handlers.TaxonCommands.Archive(ctx, command.ArchiveTaxonInput{Kind: kind, ID: id.String(), Version: version})
}

// GetCollections cài GET /collections.
func (server *Server) GetCollections(ctx context.Context, request gen.GetCollectionsRequestObject) (gen.GetCollectionsResponseObject, error) {
	views, err := server.publicTaxa(ctx, domain.TaxonKindCollection, request.Params.Locale)
	if err != nil {
		return nil, err
	}
	return gen.GetCollections200JSONResponse{TaxonViewsJSONResponse: views}, nil
}

// GetTags cài GET /tags.
func (server *Server) GetTags(ctx context.Context, request gen.GetTagsRequestObject) (gen.GetTagsResponseObject, error) {
	views, err := server.publicTaxa(ctx, domain.TaxonKindTag, request.Params.Locale)
	if err != nil {
		return nil, err
	}
	return gen.GetTags200JSONResponse{TaxonViewsJSONResponse: views}, nil
}

// ListCollections cài GET /admin/collections.
func (server *Server) ListCollections(ctx context.Context, _ gen.ListCollectionsRequestObject) (gen.ListCollectionsResponseObject, error) {
	rows, err := server.adminTaxa(ctx, domain.TaxonKindCollection)
	if err != nil {
		return nil, err
	}
	return gen.ListCollections200JSONResponse{TaxonAdminRowsJSONResponse: rows}, nil
}

// ListTags cài GET /admin/tags.
func (server *Server) ListTags(ctx context.Context, _ gen.ListTagsRequestObject) (gen.ListTagsResponseObject, error) {
	rows, err := server.adminTaxa(ctx, domain.TaxonKindTag)
	if err != nil {
		return nil, err
	}
	return gen.ListTags200JSONResponse{TaxonAdminRowsJSONResponse: rows}, nil
}

// CreateCollection cài POST /admin/collections.
func (server *Server) CreateCollection(ctx context.Context, request gen.CreateCollectionRequestObject) (gen.CreateCollectionResponseObject, error) {
	created, err := server.createTaxon(ctx, domain.TaxonKindCollection, request.Body)
	if err != nil {
		return nil, err
	}
	return gen.CreateCollection200JSONResponse{CreatedIdJSONResponse: created}, nil
}

// CreateTag cài POST /admin/tags.
func (server *Server) CreateTag(ctx context.Context, request gen.CreateTagRequestObject) (gen.CreateTagResponseObject, error) {
	created, err := server.createTaxon(ctx, domain.TaxonKindTag, request.Body)
	if err != nil {
		return nil, err
	}
	return gen.CreateTag200JSONResponse{CreatedIdJSONResponse: created}, nil
}

// UpdateCollection cài PUT /admin/collections/{id}.
func (server *Server) UpdateCollection(ctx context.Context, request gen.UpdateCollectionRequestObject) (gen.UpdateCollectionResponseObject, error) {
	if err := server.updateTaxon(ctx, domain.TaxonKindCollection, request.Id, request.Body); err != nil {
		return nil, err
	}
	return gen.UpdateCollection204Response{}, nil
}

// UpdateTag cài PUT /admin/tags/{id}.
func (server *Server) UpdateTag(ctx context.Context, request gen.UpdateTagRequestObject) (gen.UpdateTagResponseObject, error) {
	if err := server.updateTaxon(ctx, domain.TaxonKindTag, request.Id, request.Body); err != nil {
		return nil, err
	}
	return gen.UpdateTag204Response{}, nil
}

// ArchiveCollection cài DELETE /admin/collections/{id}.
func (server *Server) ArchiveCollection(ctx context.Context, request gen.ArchiveCollectionRequestObject) (gen.ArchiveCollectionResponseObject, error) {
	if err := server.archiveTaxon(ctx, domain.TaxonKindCollection, request.Id, request.Params.Version); err != nil {
		return nil, err
	}
	return gen.ArchiveCollection204Response{}, nil
}

// ArchiveTag cài DELETE /admin/tags/{id}.
func (server *Server) ArchiveTag(ctx context.Context, request gen.ArchiveTagRequestObject) (gen.ArchiveTagResponseObject, error) {
	if err := server.archiveTaxon(ctx, domain.TaxonKindTag, request.Id, request.Params.Version); err != nil {
		return nil, err
	}
	return gen.ArchiveTag204Response{}, nil
}

// ---- Nhóm sản phẩm ----

// ListProductTypes cài GET /admin/product-types.
func (server *Server) ListProductTypes(ctx context.Context, _ gen.ListProductTypesRequestObject) (gen.ListProductTypesResponseObject, error) {
	rows, err := server.handlers.ProductTypeQueries.Admin(ctx)
	if err != nil {
		return nil, err
	}
	response := make(gen.ListProductTypes200JSONResponse, 0, len(rows))
	for _, row := range rows {
		id, err := parseID(row.ID)
		if err != nil {
			return nil, err
		}
		attributes := make([]gen.ProductTypeAttributeRow, 0, len(row.Attributes))
		for _, attribute := range row.Attributes {
			attributeID, err := parseID(attribute.ID)
			if err != nil {
				return nil, err
			}
			values := make([]gen.ProductTypeValueRow, 0, len(attribute.Values))
			for _, value := range attribute.Values {
				valueID, err := parseID(value.ID)
				if err != nil {
					return nil, err
				}
				values = append(values, gen.ProductTypeValueRow{Id: valueID, Code: value.Code, Labels: fromLabels(value.Labels)})
			}
			attributes = append(attributes, gen.ProductTypeAttributeRow{Id: attributeID, Code: attribute.Code, DataType: attribute.DataType,
				Unit: optional(attribute.Unit), Required: attribute.Required, Variant: attribute.Variant, Labels: fromLabels(attribute.Labels), Values: values})
		}
		warnings := make([]gen.LocalizedTextDto, 0, len(row.Warnings))
		for _, warning := range row.Warnings {
			warnings = append(warnings, gen.LocalizedTextDto{Locale: warning.Locale, Text: warning.Text})
		}
		response = append(response, gen.ProductTypeAdminRow{Id: id, Code: row.Code, SortOrder: row.SortOrder, Archived: row.Archived, Version: row.Version,
			Names: fromLabels(row.Names), Attributes: attributes, RequiresSafetyInfo: row.RequiresSafetyInfo, Warnings: warnings})
	}
	return response, nil
}

// CreateProductType cài POST /admin/product-types.
func (server *Server) CreateProductType(ctx context.Context, request gen.CreateProductTypeRequestObject) (gen.CreateProductTypeResponseObject, error) {
	id, err := server.handlers.ProductTypeCommands.Create(ctx, command.CreateProductTypeInput{Code: request.Body.Code, SortOrder: request.Body.SortOrder,
		Names: toLabels(request.Body.Names), Attributes: toAttributeSpecs(request.Body.Attributes)})
	if err != nil {
		return nil, err
	}
	return gen.CreateProductType200JSONResponse{CreatedIdJSONResponse: gen.CreatedIdJSONResponse(id)}, nil
}

// UpdateProductType cài PUT /admin/product-types/{id}.
func (server *Server) UpdateProductType(ctx context.Context, request gen.UpdateProductTypeRequestObject) (gen.UpdateProductTypeResponseObject, error) {
	err := server.handlers.ProductTypeCommands.Update(ctx, command.UpdateProductTypeInput{ID: request.Id.String(), SortOrder: request.Body.SortOrder,
		Names: toLabels(request.Body.Names), Attributes: toAttributeSpecs(request.Body.Attributes), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.UpdateProductType204Response{}, nil
}

// SetProductTypeSafety cài PUT /admin/product-types/{id}/safety.
func (server *Server) SetProductTypeSafety(ctx context.Context, request gen.SetProductTypeSafetyRequestObject) (gen.SetProductTypeSafetyResponseObject, error) {
	err := server.handlers.ProductTypeCommands.SetSafety(ctx, command.SetProductTypeSafetyInput{ID: request.Id.String(), RequiresSafetyInfo: request.Body.RequiresSafetyInfo,
		Warnings: toLocalizedTexts(request.Body.Warnings), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.SetProductTypeSafety204Response{}, nil
}

// ArchiveProductType cài DELETE /admin/product-types/{id}.
func (server *Server) ArchiveProductType(ctx context.Context, request gen.ArchiveProductTypeRequestObject) (gen.ArchiveProductTypeResponseObject, error) {
	if err := server.handlers.ProductTypeCommands.Archive(ctx, command.ArchiveProductTypeInput{ID: request.Id.String(), Version: request.Params.Version}); err != nil {
		return nil, err
	}
	return gen.ArchiveProductType204Response{}, nil
}
