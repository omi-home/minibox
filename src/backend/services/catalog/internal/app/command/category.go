package command

import (
	"context"
	"slices"

	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// CreateCategoryInput là dữ liệu tạo danh mục; ParentID rỗng = gốc, Translations bắt buộc có vi.
type CreateCategoryInput struct {
	ParentID     string
	SortOrder    int32
	Translations []domain.Translation
}

// Validate kiểm có 1..MaxTranslations bản dịch (chi tiết do aggregate kiểm); sai trả domain.ErrValidationFailed.
func (input CreateCategoryInput) Validate() error {
	return validateTranslationCount(len(input.Translations))
}

// UpdateCategoryInput là dữ liệu sửa thứ tự và bộ bản dịch (thay hết bộ cũ); Version là phiên bản client đã đọc.
type UpdateCategoryInput struct {
	ID           string
	SortOrder    int32
	Translations []domain.Translation
	Version      int64
}

// Validate kiểm có 1..MaxTranslations bản dịch; sai trả domain.ErrValidationFailed.
func (input UpdateCategoryInput) Validate() error {
	return validateTranslationCount(len(input.Translations))
}

// MoveCategoryInput là dữ liệu chuyển danh mục sang cha khác; ParentID rỗng = lên gốc.
type MoveCategoryInput struct {
	ID       string
	ParentID string
	Version  int64
}

// ArchiveCategoryInput là dữ liệu xóa mềm danh mục.
type ArchiveCategoryInput struct {
	ID      string
	Version int64
}

// Categories gom các lệnh ghi danh mục (tạo, sửa, di chuyển, xóa mềm); mọi lệnh cần app.PermissionCategoryManage và ghi
// audit mỗi event trong cùng transaction.
type Categories struct {
	unitOfWork app.UnitOfWork
	categories app.CategoryRepository
	now        app.Clock
}

// NewCategories ghép handler từ các port (gọi ở cmd/catalog).
func NewCategories(unitOfWork app.UnitOfWork, categories app.CategoryRepository, now app.Clock) *Categories {
	return &Categories{unitOfWork: unitOfWork, categories: categories, now: now}
}

// Create tạo danh mục dưới cha đang hoạt động (kiểm dưới khoá cây), slug không trùng; trả id mới.
// Lỗi: domain.ErrValidationFailed; authz.ErrForbidden; domain.ErrCategoryNotFound (cha không có/đã xóa); lỗi bản dịch của
// domain.NewCategory; domain.ErrCategorySlugTaken.
func (handler *Categories) Create(ctx context.Context, input CreateCategoryInput) (string, error) {
	if err := input.Validate(); err != nil {
		return "", err
	}
	if err := authz.Ensure(ctx, app.PermissionCategoryManage, ""); err != nil {
		return "", err
	}
	id := newID()
	err := handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		tree, err := handler.categories.LockTree(ctx)
		if err != nil {
			return err
		}
		if input.ParentID != "" && !activeIn(tree, input.ParentID) {
			return domain.ErrCategoryNotFound
		}
		category, err := domain.NewCategory(id, input.ParentID, input.SortOrder, input.Translations, handler.now())
		if err != nil {
			return err
		}
		if err := handler.ensureSlugsFree(ctx, category); err != nil {
			return err
		}
		if err := handler.categories.Add(ctx, category); err != nil {
			return err
		}
		return writeEvents(ctx, category.PullEvents())
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// Update sửa thứ tự và bộ bản dịch; slug đổi thì slug cũ vào lịch sử.
// Lỗi: domain.ErrValidationFailed; authz.ErrForbidden; domain.ErrCategoryNotFound; lỗi của Category.Update;
// domain.ErrCategorySlugTaken; domain.ErrVersionConflict (kiểm sau dữ liệu, để lỗi nghiệp vụ được báo trước).
func (handler *Categories) Update(ctx context.Context, input UpdateCategoryInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	if err := authz.Ensure(ctx, app.PermissionCategoryManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		category, err := handler.categories.GetForUpdate(ctx, input.ID)
		if err != nil {
			return err
		}
		if err := category.Update(input.SortOrder, input.Translations, handler.now()); err != nil {
			return err
		}
		if err := handler.ensureSlugsFree(ctx, category); err != nil {
			return err
		}
		return handler.save(ctx, category, input.Version)
	})
}

// Move chuyển danh mục sang cha đang hoạt động (kiểm dưới khoá cây); aggregate chặn vòng cha–con.
// Lỗi: authz.ErrForbidden; domain.ErrCategoryNotFound (danh mục hoặc cha); domain.ErrCategoryCycle; domain.ErrCategoryArchived;
// domain.ErrVersionConflict.
func (handler *Categories) Move(ctx context.Context, input MoveCategoryInput) error {
	if err := authz.Ensure(ctx, app.PermissionCategoryManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		tree, err := handler.categories.LockTree(ctx)
		if err != nil {
			return err
		}
		category, err := handler.categories.GetForUpdate(ctx, input.ID)
		if err != nil {
			return err
		}
		if input.ParentID != "" && !activeIn(tree, input.ParentID) {
			return domain.ErrCategoryNotFound
		}
		parents := make(map[string]string, len(tree))
		for _, node := range tree {
			parents[node.ID] = node.ParentID
		}
		if err := category.MoveTo(input.ParentID, parents, handler.now()); err != nil {
			return err
		}
		return handler.save(ctx, category, input.Version)
	})
}

// Archive xóa mềm danh mục không còn con đang hoạt động (kiểm dưới khoá cây); đã xóa thì thành công, không kiểm phiên bản.
// Lỗi: authz.ErrForbidden; domain.ErrCategoryNotFound; domain.ErrCategoryHasActiveChildren; domain.ErrVersionConflict.
func (handler *Categories) Archive(ctx context.Context, input ArchiveCategoryInput) error {
	if err := authz.Ensure(ctx, app.PermissionCategoryManage, ""); err != nil {
		return err
	}
	return handler.unitOfWork.Do(ctx, func(ctx context.Context) error {
		tree, err := handler.categories.LockTree(ctx)
		if err != nil {
			return err
		}
		category, err := handler.categories.GetForUpdate(ctx, input.ID)
		if err != nil {
			return err
		}
		if category.ArchivedAt() != nil {
			return nil
		}
		hasActiveChildren := slices.ContainsFunc(tree, func(node app.CategoryNode) bool { return node.ParentID == category.ID() && !node.Archived })
		if err := category.Archive(hasActiveChildren, handler.now()); err != nil {
			return err
		}
		return handler.save(ctx, category, input.Version)
	})
}

func (handler *Categories) ensureSlugsFree(ctx context.Context, category *domain.Category) error {
	taken, err := handler.categories.AnySlugTaken(ctx, category.ID(), category.Translations())
	if err != nil {
		return err
	}
	if taken {
		return domain.ErrCategorySlugTaken
	}
	return nil
}

// save lưu danh mục khi version client gửi khớp bản đã tải, rồi ghi audit các event.
func (handler *Categories) save(ctx context.Context, category *domain.Category, version int64) error {
	if category.Version() != version {
		return domain.ErrVersionConflict
	}
	if err := handler.categories.Update(ctx, category); err != nil {
		return err
	}
	return writeEvents(ctx, category.PullEvents())
}

// activeIn báo id là danh mục chưa xóa trong tree.
func activeIn(tree []app.CategoryNode, id string) bool {
	return slices.ContainsFunc(tree, func(node app.CategoryNode) bool { return node.ID == id && !node.Archived })
}
