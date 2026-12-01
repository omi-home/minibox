// Package query chứa các truy vấn của service catalog: input + DTO + handler, đọc qua port chiếu thẳng DTO (không dựng
// aggregate, không mở transaction). Truy vấn công khai theo locale (cây danh mục, bộ sưu tập, thẻ) không đòi quyền; bản dịch
// đi theo chuỗi fallback của bản sao locale, thiếu hết dùng vi.
package query

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"minibox/pkg/authz"
	"minibox/services/catalog/internal/app"
	"minibox/services/catalog/internal/domain"
)

// localeMaxLength là độ dài tối đa của locale của request.
const localeMaxLength = 35

// LocaleReader đọc bản sao locale (bảng locale_replica) để dựng chuỗi fallback.
type LocaleReader interface {
	// LocaleReplicas trả mã locale → trạng thái bật và fallback.
	LocaleReplicas(ctx context.Context) (map[string]domain.LocaleReplica, error)
}

// localeChain kiểm locale của request (BCP 47, tối đa localeMaxLength ký tự) rồi dựng chuỗi fallback.
// Lỗi: domain.ErrValidationFailed.
func localeChain(ctx context.Context, locales LocaleReader, locale string) ([]string, error) {
	if len(locale) > localeMaxLength || !domain.IsValidLocale(locale) {
		return nil, domain.ErrValidationFailed
	}
	replicas, err := locales.LocaleReplicas(ctx)
	if err != nil {
		return nil, err
	}
	return domain.LocaleChain(locale, replicas), nil
}

// CategoryTextRow là một bản dịch (thuộc chuỗi fallback) của danh mục đang hoạt động; ParentID rỗng = gốc.
type CategoryTextRow struct {
	ID        string
	ParentID  string
	SortOrder int32
	Text      domain.Translation
}

// CategoryAdminRow là danh mục kèm mọi bản dịch (sắp theo locale) cho trang quản trị.
type CategoryAdminRow struct {
	ID           string
	ParentID     string
	SortOrder    int32
	Archived     bool
	Version      int64
	Translations []domain.Translation
}

// CategoryReader đọc danh mục cho truy vấn; tầng store cài bằng query sqlc, ngoài transaction.
type CategoryReader interface {
	LocaleReader
	// ListAllCategories trả mọi danh mục (kể cả đã xóa) kèm mọi bản dịch.
	ListAllCategories(ctx context.Context) ([]CategoryAdminRow, error)
	// ListActiveCategoryTexts trả bản dịch thuộc locales của danh mục đang hoạt động (nhiều dòng mỗi danh mục).
	ListActiveCategoryTexts(ctx context.Context, locales []string) ([]CategoryTextRow, error)
}

// CategoryTreeNode là nút cây công khai; Text.Locale khác locale yêu cầu là bản fallback (trang đặt noindex).
type CategoryTreeNode struct {
	ID       string
	Text     domain.Translation
	Children []CategoryTreeNode
}

// CategoryAdminNode là nút cây quản trị.
type CategoryAdminNode struct {
	CategoryAdminRow
	Children []CategoryAdminNode
}

// Categories đọc cây danh mục.
type Categories struct {
	reader CategoryReader
}

// NewCategories ghép handler từ port đọc (gọi ở cmd/catalog).
func NewCategories(reader CategoryReader) *Categories {
	return &Categories{reader: reader}
}

// Tree trả cây danh mục đang hoạt động theo locale (công khai): mỗi danh mục một bản dịch tốt nhất theo chuỗi fallback,
// anh em sắp theo thứ tự rồi tên; danh mục có cha đã xóa bị bỏ cùng nhánh. Lỗi: domain.ErrValidationFailed nếu locale sai dạng.
func (handler *Categories) Tree(ctx context.Context, locale string) ([]CategoryTreeNode, error) {
	chain, err := localeChain(ctx, handler.reader, locale)
	if err != nil {
		return nil, err
	}
	rows, err := handler.reader.ListActiveCategoryTexts(ctx, chain)
	if err != nil {
		return nil, err
	}
	best := domain.PickPerKey(rows, func(row CategoryTextRow) string { return row.ID }, func(row CategoryTextRow) string { return row.Text.Locale }, chain)
	return buildTree(slices.Collect(maps.Values(best)), func(row CategoryTextRow) (string, string) { return row.ID, row.ParentID },
		func(left, right CategoryTextRow) int {
			return cmp.Or(cmp.Compare(left.SortOrder, right.SortOrder), cmp.Compare(left.Text.Name, right.Text.Name))
		},
		func(row CategoryTextRow, children []CategoryTreeNode) CategoryTreeNode {
			return CategoryTreeNode{ID: row.ID, Text: row.Text, Children: children}
		}), nil
}

// AdminTree trả cây quản trị (kể cả đã xóa, mọi bản dịch), anh em sắp theo thứ tự rồi tên vi.
// Lỗi: authz.ErrForbidden nếu thiếu app.PermissionCategoryManage.
func (handler *Categories) AdminTree(ctx context.Context) ([]CategoryAdminNode, error) {
	if err := authz.Ensure(ctx, app.PermissionCategoryManage, ""); err != nil {
		return nil, err
	}
	rows, err := handler.reader.ListAllCategories(ctx)
	if err != nil {
		return nil, err
	}
	return buildTree(rows, func(row CategoryAdminRow) (string, string) { return row.ID, row.ParentID },
		func(left, right CategoryAdminRow) int {
			return cmp.Or(cmp.Compare(left.SortOrder, right.SortOrder), cmp.Compare(defaultName(left.Translations), defaultName(right.Translations)))
		},
		func(row CategoryAdminRow, children []CategoryAdminNode) CategoryAdminNode {
			return CategoryAdminNode{CategoryAdminRow: row, Children: children}
		}), nil
}

// buildTree gom con theo cha bắt đầu từ các gốc (cha rỗng), anh em sắp bằng compare; nút có cha không nằm trong rows bị bỏ
// cùng nhánh, mỗi id chỉ dựng một lần (phòng dữ liệu hỏng có vòng).
func buildTree[Row, Node any](rows []Row, ids func(Row) (id, parentID string), compare func(Row, Row) int, build func(Row, []Node) Node) []Node {
	byParent := map[string][]Row{}
	for _, row := range rows {
		_, parentID := ids(row)
		byParent[parentID] = append(byParent[parentID], row)
	}
	visited := map[string]bool{}
	var level func(parentID string) []Node
	level = func(parentID string) []Node {
		children := slices.Clone(byParent[parentID])
		slices.SortStableFunc(children, compare)
		nodes := []Node{}
		for _, child := range children {
			id, _ := ids(child)
			if visited[id] {
				continue
			}
			visited[id] = true
			nodes = append(nodes, build(child, level(id)))
		}
		return nodes
	}
	return level("")
}

// defaultName trả tên ở DefaultLocale (rỗng nếu thiếu) để sắp danh sách quản trị.
func defaultName(translations []domain.Translation) string {
	if index := slices.IndexFunc(translations, func(text domain.Translation) bool { return text.Locale == domain.DefaultLocale }); index >= 0 {
		return translations[index].Name
	}
	return ""
}
