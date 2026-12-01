package api

import (
	"context"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"minibox/services/catalog/internal/api/gen"
	"minibox/services/catalog/internal/app/command"
	"minibox/services/catalog/internal/app/query"
	"minibox/services/catalog/internal/domain"
)

// ---- Upload ----

// RequestUpload cài POST /admin/uploads.
func (server *Server) RequestUpload(ctx context.Context, request gen.RequestUploadRequestObject) (gen.RequestUploadResponseObject, error) {
	ticket, err := server.handlers.UploadCommands.Request(ctx, command.RequestUploadInput{FileName: request.Body.FileName, ContentType: request.Body.ContentType,
		Size: request.Body.Size, Purpose: valueOf(request.Body.Purpose)})
	if err != nil {
		return nil, err
	}
	id, err := parseID(ticket.ID)
	if err != nil {
		return nil, err
	}
	return gen.RequestUpload200JSONResponse{Id: id, Url: ticket.URL, ContentType: ticket.ContentType, ExpiresAt: ticket.ExpiresAt}, nil
}

// CompleteUpload cài POST /admin/uploads/{id}/complete.
func (server *Server) CompleteUpload(ctx context.Context, request gen.CompleteUploadRequestObject) (gen.CompleteUploadResponseObject, error) {
	if err := server.handlers.UploadCommands.Complete(ctx, request.Id.String()); err != nil {
		return nil, err
	}
	return gen.CompleteUpload204Response{}, nil
}

// GetUpload cài GET /admin/uploads/{id}.
func (server *Server) GetUpload(ctx context.Context, request gen.GetUploadRequestObject) (gen.GetUploadResponseObject, error) {
	view, err := server.handlers.FileQueries.Upload(ctx, request.Id.String())
	if err != nil {
		return nil, err
	}
	return gen.GetUpload200JSONResponse{Id: request.Id, Purpose: view.Purpose, FileName: view.FileName, ContentType: view.ContentType, Size: view.Size,
		Status: view.Status, RejectReason: optional(view.RejectReason), Sha256: optional(view.Sha256), CreatedAt: view.CreatedAt}, nil
}

// ---- File số ----

// ListProductFiles cài GET /admin/products/{id}/files.
func (server *Server) ListProductFiles(ctx context.Context, request gen.ListProductFilesRequestObject) (gen.ListProductFilesResponseObject, error) {
	files, err := server.handlers.FileQueries.ProductFiles(ctx, request.Id.String())
	if err != nil {
		return nil, err
	}
	response := make(gen.ListProductFiles200JSONResponse, 0, len(files))
	for _, file := range files {
		view, err := digitalFileView(file)
		if err != nil {
			return nil, err
		}
		response = append(response, view)
	}
	return response, nil
}

func digitalFileView(file query.DigitalFileView) (gen.DigitalFileView, error) {
	id, err := parseID(file.ID)
	if err != nil {
		return gen.DigitalFileView{}, err
	}
	productID, err := parseID(file.ProductID)
	if err != nil {
		return gen.DigitalFileView{}, err
	}
	variantID, err := optionalID(file.VariantID)
	if err != nil {
		return gen.DigitalFileView{}, err
	}
	versions := make([]gen.FileVersionView, 0, len(file.Versions))
	for _, version := range file.Versions {
		uploadID, err := parseID(version.UploadID)
		if err != nil {
			return gen.DigitalFileView{}, err
		}
		versions = append(versions, gen.FileVersionView{Number: version.Number, UploadId: uploadID, Sha256: version.Sha256, Size: version.Size,
			Kind: version.Kind, FileName: version.FileName, CreatedBy: version.CreatedBy, CreatedAt: version.CreatedAt})
	}
	view := gen.DigitalFileView{Id: id, ProductId: productID, VariantId: variantID, Name: file.Name, Version: file.Version, Versions: versions}
	if source := file.Source; source != nil {
		evidence, err := optionalID(source.EvidenceUploadID)
		if err != nil {
			return gen.DigitalFileView{}, err
		}
		var validUntil *openapi_types.Date
		if source.ValidUntil != nil {
			validUntil = &openapi_types.Date{Time: *source.ValidUntil}
		}
		view.Source = &gen.FileSourceDto{Kind: source.Kind, Owner: optional(source.Owner), SourceUrl: optional(source.SourceURL), License: optional(source.License),
			EvidenceUploadId: evidence, ValidUntil: validUntil, Scope: optional(source.Scope), Attribution: optional(source.Attribution),
			PrintForSale: source.PrintForSale, DistributeFile: source.DistributeFile, GrantBuyerPrintForSale: source.GrantBuyerPrintForSale, ShareAlike: source.ShareAlike}
	}
	if license := file.License; license != nil {
		view.License = &gen.SaleLicenseDto{Kind: license.Kind, ForbidRedistribution: license.ForbidRedistribution, IncludeAttribution: license.IncludeAttribution}
	}
	return view, nil
}

// CreateDigitalFile cài POST /admin/products/{id}/files.
func (server *Server) CreateDigitalFile(ctx context.Context, request gen.CreateDigitalFileRequestObject) (gen.CreateDigitalFileResponseObject, error) {
	id, err := server.handlers.DigitalFileCommands.Create(ctx, command.CreateDigitalFileInput{ProductID: request.Id.String(), VariantID: idOf(request.Body.VariantId),
		Name: request.Body.Name, UploadID: request.Body.UploadId.String()})
	if err != nil {
		return nil, err
	}
	return gen.CreateDigitalFile200JSONResponse{CreatedIdJSONResponse: gen.CreatedIdJSONResponse(id)}, nil
}

// AddFileVersion cài POST /admin/files/{id}/versions.
func (server *Server) AddFileVersion(ctx context.Context, request gen.AddFileVersionRequestObject) (gen.AddFileVersionResponseObject, error) {
	number, err := server.handlers.DigitalFileCommands.AddVersion(ctx, command.AddFileVersionInput{FileID: request.Id.String(),
		UploadID: request.Body.UploadId.String(), Version: request.Body.Version})
	if err != nil {
		return nil, err
	}
	return gen.AddFileVersion200JSONResponse(number), nil
}

// SetFileRights cài PUT /admin/files/{id}/rights; source null trả domain.ErrFileSourceInvalid.
func (server *Server) SetFileRights(ctx context.Context, request gen.SetFileRightsRequestObject) (gen.SetFileRightsResponseObject, error) {
	body := request.Body.Source
	if body == nil {
		return nil, domain.ErrFileSourceInvalid
	}
	var validUntil *time.Time
	if body.ValidUntil != nil {
		validUntil = &body.ValidUntil.Time
	}
	source := domain.FileSource{Kind: body.Kind, Owner: valueOf(body.Owner), SourceURL: valueOf(body.SourceUrl), License: valueOf(body.License),
		EvidenceUploadID: evidenceID(idOf(body.EvidenceUploadId)), ValidUntil: validUntil, Scope: valueOf(body.Scope), Attribution: valueOf(body.Attribution),
		PrintForSale: body.PrintForSale, DistributeFile: body.DistributeFile, GrantBuyerPrintForSale: body.GrantBuyerPrintForSale, ShareAlike: body.ShareAlike}
	var license *domain.SaleLicense
	if requested := request.Body.License; requested != nil {
		license = &domain.SaleLicense{Kind: requested.Kind, ForbidRedistribution: requested.ForbidRedistribution, IncludeAttribution: requested.IncludeAttribution}
	}
	if err := server.handlers.DigitalFileCommands.SetRights(ctx, command.SetFileRightsInput{FileID: request.Id.String(), Source: source, License: license,
		Version: request.Body.Version}); err != nil {
		return nil, err
	}
	return gen.SetFileRights204Response{}, nil
}

// ---- Media sản phẩm ----

// GetProductMedia cài GET /admin/products/{id}/media.
func (server *Server) GetProductMedia(ctx context.Context, request gen.GetProductMediaRequestObject) (gen.GetProductMediaResponseObject, error) {
	view, err := server.handlers.GalleryQueries.ProductMedia(ctx, request.Id.String())
	if err != nil {
		return nil, err
	}
	media := make([]gen.ProductMediaDto, 0, len(view.Media))
	for _, item := range view.Media {
		mediaID, err := parseID(item.MediaID)
		if err != nil {
			return nil, err
		}
		variantID, err := optionalID(item.VariantID)
		if err != nil {
			return nil, err
		}
		media = append(media, gen.ProductMediaDto{MediaId: mediaID, VariantId: variantID, Alt: fromLocalizedTexts(item.Alt)})
	}
	previews := make([]gen.ProductPreviewView, 0, len(view.Previews))
	for _, preview := range view.Previews {
		variantID, err := optionalID(preview.VariantID)
		if err != nil {
			return nil, err
		}
		previews = append(previews, gen.ProductPreviewView{Bucket: domain.PreviewBucket, Key: domain.PreviewKey(preview.Sha256), Sha256: preview.Sha256, VariantId: variantID})
	}
	return gen.GetProductMedia200JSONResponse{Version: view.Version, Media: media, Previews: previews}, nil
}

// SetProductMedia cài PUT /admin/products/{id}/media.
func (server *Server) SetProductMedia(ctx context.Context, request gen.SetProductMediaRequestObject) (gen.SetProductMediaResponseObject, error) {
	media := make([]domain.ProductMedia, 0, len(request.Body.Media))
	for _, item := range request.Body.Media {
		media = append(media, domain.ProductMedia{MediaID: evidenceID(item.MediaId.String()), VariantID: idOf(item.VariantId), Alt: toLocalizedTexts(item.Alt)})
	}
	if err := server.handlers.GalleryCommands.SetMedia(ctx, command.SetProductMediaInput{ProductID: request.Id.String(), Media: media,
		Version: request.Body.Version}); err != nil {
		return nil, err
	}
	return gen.SetProductMedia204Response{}, nil
}

// SetProductPreviews cài PUT /admin/products/{id}/previews.
func (server *Server) SetProductPreviews(ctx context.Context, request gen.SetProductPreviewsRequestObject) (gen.SetProductPreviewsResponseObject, error) {
	previews := make([]domain.ProductPreview, 0, len(request.Body.Previews))
	for _, item := range request.Body.Previews {
		previews = append(previews, domain.ProductPreview{Sha256: item.Sha256, VariantID: idOf(item.VariantId)})
	}
	if err := server.handlers.GalleryCommands.SetPreviews(ctx, command.SetProductPreviewsInput{ProductID: request.Id.String(), Previews: previews,
		Version: request.Body.Version}); err != nil {
		return nil, err
	}
	return gen.SetProductPreviews204Response{}, nil
}
