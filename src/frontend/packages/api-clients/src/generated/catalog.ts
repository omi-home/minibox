// File sinh bởi packages/api-clients/scripts/gen.mjs từ contracts/openapi/catalog.yaml — không sửa tay.
export interface paths {
    "/categories": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Cây danh mục đang hoạt động theo locale, bản dịch theo chuỗi fallback (công khai). */
        get: operations["getCategoryTree"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/categories": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Cây danh mục quản trị, kể cả đã xóa, mọi bản dịch (cần quyền catalog.category.manage). */
        get: operations["listCategoryTree"];
        put?: never;
        /** Tạo danh mục (cần quyền catalog.category.manage); trả Id. */
        post: operations["createCategory"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/categories/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Sửa thứ tự và bộ bản dịch; slug đổi thì slug cũ vào lịch sử (cần quyền catalog.category.manage). */
        put: operations["updateCategory"];
        post?: never;
        /** Xóa mềm danh mục không còn con đang hoạt động (cần quyền catalog.category.manage). */
        delete: operations["archiveCategory"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/categories/{id}/parent": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Chuyển danh mục sang cha khác, chặn vòng cha–con (cần quyền catalog.category.manage). */
        put: operations["moveCategory"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/collections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Bộ sưu tập đang hoạt động theo locale, bản dịch theo chuỗi fallback (công khai). */
        get: operations["getCollections"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/collections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Bộ sưu tập kể cả đã xóa, mọi bản dịch (cần quyền catalog.collection.manage). */
        get: operations["listCollections"];
        put?: never;
        /** Tạo bộ sưu tập (cần quyền catalog.collection.manage); trả Id. */
        post: operations["createCollection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/collections/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Sửa thứ tự và bộ bản dịch của bộ sưu tập (cần quyền catalog.collection.manage). */
        put: operations["updateCollection"];
        post?: never;
        /** Xóa mềm bộ sưu tập (cần quyền catalog.collection.manage). */
        delete: operations["archiveCollection"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/tags": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Thẻ đang hoạt động theo locale, bản dịch theo chuỗi fallback (công khai). */
        get: operations["getTags"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/tags": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Thẻ kể cả đã xóa, mọi bản dịch (cần quyền catalog.collection.manage). */
        get: operations["listTags"];
        put?: never;
        /** Tạo thẻ (cần quyền catalog.collection.manage); trả Id. */
        post: operations["createTag"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/tags/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Sửa thứ tự và bộ bản dịch của thẻ (cần quyền catalog.collection.manage). */
        put: operations["updateTag"];
        post?: never;
        /** Xóa mềm thẻ (cần quyền catalog.collection.manage). */
        delete: operations["archiveTag"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/product-types": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Nhóm sản phẩm kèm bộ thuộc tính, kể cả đã xóa (cần quyền catalog.attribute.manage). */
        get: operations["listProductTypes"];
        put?: never;
        /** Tạo nhóm sản phẩm kèm bộ thuộc tính (cần quyền catalog.attribute.manage); trả Id. */
        post: operations["createProductType"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/product-types/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Sửa thứ tự, tên và bộ thuộc tính (khớp theo mã, giữ Id) (cần quyền catalog.attribute.manage). */
        put: operations["updateProductType"];
        post?: never;
        /** Xóa mềm nhóm sản phẩm (cần quyền catalog.attribute.manage). */
        delete: operations["archiveProductType"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/product-types/{id}/safety": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Đặt cờ bắt buộc thông tin an toàn và cảnh báo chung của nhóm (cần quyền catalog.attribute.manage). */
        put: operations["setProductTypeSafety"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Tạo sản phẩm nháp trong nhóm + danh mục đang hoạt động (cần quyền catalog.product.manage); trả Id. */
        post: operations["createProduct"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/review-batch": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Duyệt hàng loạt (cần quyền catalog.product.approve); mỗi sản phẩm một transaction, trả kết quả từng sản phẩm theo thứ tự gửi. */
        post: operations["reviewProducts"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Chi tiết quản trị của sản phẩm kèm biến thể (cần quyền catalog.product.manage). */
        get: operations["getProduct"];
        /** Sửa nhóm, danh mục, bản dịch, giá trị thuộc tính (thay trọn) (cần quyền catalog.product.manage). */
        put: operations["updateProduct"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/collections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Thay trọn bộ sưu tập của sản phẩm, không đụng thẻ (cần quyền catalog.collection.manage). */
        put: operations["setProductCollections"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/tags": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Thay trọn thẻ của sản phẩm, không đụng bộ sưu tập (cần quyền catalog.collection.manage). */
        put: operations["setProductTags"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/variants": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Thêm biến thể cho một tổ hợp được chọn (cần quyền catalog.product.manage); trả Id. */
        post: operations["addVariant"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/variants/{variantId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Sửa dữ liệu riêng của biến thể (thay trọn; SKU và tổ hợp không đổi) (cần quyền catalog.product.manage). */
        put: operations["updateVariant"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/variants/{variantId}/active": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Vô hiệu hoặc kích hoạt lại biến thể (cần quyền catalog.product.manage). */
        put: operations["setVariantActive"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/variants/{variantId}/barcode": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Mã vạch Code128 hoặc QR (SVG) sinh từ SKU của biến thể (cần quyền catalog.product.manage). */
        get: operations["getVariantBarcode"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/variants/{variantId}/price": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Đặt giá bán VND của biến thể, ghi lịch sử; sản phẩm đang bán thì vào bản sửa chờ duyệt (cần quyền catalog.price.write). */
        put: operations["setVariantPrice"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/variants/{variantId}/prices": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Lịch sử đặt giá của biến thể, mới nhất trước (cần quyền catalog.price.write). */
        get: operations["getVariantPriceHistory"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/variants/{variantId}/cost": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Cấu phần chi phí ước tính của biến thể (cần quyền catalog.price.write). */
        get: operations["getVariantCost"];
        /** Thay trọn cấu phần chi phí ước tính, không đổi giá bán (cần quyền catalog.price.write). */
        put: operations["setVariantCost"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/status-history": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Lịch sử chuyển trạng thái theo thời gian (cần quyền catalog.product.manage). */
        get: operations["getProductStatusHistory"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/submit": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Gửi duyệt; thiếu biến thể/giá/media/thuộc tính/thông tin an toàn/quyền file thì 409 kèm danh sách mã (cần quyền catalog.product.submit). */
        post: operations["submitProduct"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/review": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Duyệt/từ chối/tạm dừng/mở bán lại/lưu trữ; người gửi không tự duyệt (cần quyền catalog.product.approve). */
        post: operations["reviewProduct"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/revision": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Bản sửa đang mở của sản phẩm đang bán kèm khác biệt so với bản đang bán (cần quyền catalog.product.manage). */
        get: operations["getProductRevision"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/revision/submit": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Gửi duyệt bản sửa đang mở (cần quyền catalog.product.submit). */
        post: operations["submitProductRevision"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/revision/review": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Duyệt (áp vào bản đang bán) hoặc từ chối bản sửa; người gửi không tự duyệt (cần quyền catalog.product.approve). */
        post: operations["reviewProductRevision"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/safety": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Hồ sơ an toàn quản trị (cảnh báo của nhóm, thông tin sử dụng, tuyên bố) (cần quyền catalog.product.manage). */
        get: operations["getProductSafety"];
        /** Thay thông tin sử dụng và tuyên bố an toàn; sản phẩm đang bán thì vào bản sửa chờ duyệt (cần quyền catalog.product.manage). */
        put: operations["setProductSafety"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/media": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Ảnh công khai và asset xem trước 3D của sản phẩm (cần quyền catalog.product.manage); chưa có media thì rỗng, version 0. */
        get: operations["getProductMedia"];
        /** Thay danh sách ảnh công khai (thứ tự = thứ tự mảng, tham chiếu id media của content, alt theo locale có vi) (cần quyền catalog.product.manage). */
        put: operations["setProductMedia"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/previews": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Thay danh sách asset xem trước 3D (chỉ mã băm; key preview/{sha256}.glb ở catalog-preview do hệ thống suy ra) (cần quyền catalog.product.manage). */
        put: operations["setProductPreviews"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/uploads": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Xin presigned PUT vào quarantine/ cho file in hoặc tệp căn cứ (cần quyền catalog.file.manage); client PUT xong gọi /complete. */
        post: operations["requestUpload"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/uploads/{id}/complete": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Báo đã PUT xong; upload chuyển sang kiểm định dạng + quét mã độc chạy nền (cần quyền catalog.file.manage). Gọi lặp an toàn. */
        post: operations["completeUpload"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/uploads/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Trạng thái upload (cần quyền catalog.file.manage). */
        get: operations["getUpload"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{id}/files": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** File số của sản phẩm kèm mọi phiên bản, hồ sơ nguồn và giấy phép bán (cần quyền catalog.file.manage). */
        get: operations["listProductFiles"];
        put?: never;
        /** Tạo file số liên kết sản phẩm/biến thể với phiên bản 1 từ upload file in đã đạt kiểm (cần quyền catalog.file.manage); trả Id. */
        post: operations["createDigitalFile"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/files/{id}/versions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Thêm phiên bản mới (bản cũ giữ nguyên) từ upload file in đã đạt kiểm (cần quyền catalog.file.manage); trả số phiên bản mới. */
        post: operations["addFileVersion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/files/{id}/rights": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Đặt hồ sơ nguồn, ba quyền và giấy phép bán kèm file (thay bộ cũ) (cần quyền catalog.file.manage). */
        put: operations["setFileRights"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/variants/prices": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Giá hiện hành của biến thể đang bán thuộc sản phẩm published (công khai, cho order/shop); biến thể khác bị bỏ. */
        get: operations["getVariantPrices"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/variants/{variantId}/supply": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Tách số lượng lấy từ tồn/in theo đơn/không đáp ứng và nhãn theo phương thức cung cấp (công khai; biến thể đang bán của sản phẩm published). */
        get: operations["getVariantSupply"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/products/{slug}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Chi tiết sản phẩm published theo slug hiện hành ở một locale thuộc chuỗi fallback (công khai; chỉ trường hiển thị, không khoá bucket catalog-files). */
        get: operations["getPublicProduct"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/products/{id}/safety": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Cảnh báo của nhóm, thông tin sử dụng và tuyên bố an toàn của sản phẩm published theo locale có fallback (công khai; không lộ tệp căn cứ). */
        get: operations["getPublicProductSafety"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/search": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Tìm biến thể đang bán theo SKU chính xác → tên chứa cụm tìm (bỏ dấu) → gợi ý gần đúng (pg_trgm); lọc và sắp xếp (công khai). Cần q, categoryId hoặc taxonId. */
        get: operations["searchCatalog"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/search/facets": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Facet đếm biến thể trên đúng tập kết quả của /search cùng tham số (trước khi cắt limit; công khai). */
        get: operations["searchCatalogFacets"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/slug-redirects/{kind}/{slug}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Slug hiện hành của đối tượng công khai từng dùng slug cũ (shop redirect 301); 404 nếu slug đang là slug hiện hành, không có trong lịch sử hoặc đối tượng không công khai. */
        get: operations["resolveSlugRedirect"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/slugs/{kind}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Slug hiện hành ở mọi locale có bản dịch của mọi đối tượng công khai cùng loại (sản phẩm published, danh mục/taxon chưa xóa), cho sitemap và hreflang của shop. */
        get: operations["listPublicSlugs"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        CategoryTranslationDto: {
            locale: string;
            name: string;
            /** @description Mô tả; null hoặc vắng = không có. */
            description?: string | null;
            slug: string;
        };
        CategoryTreeNode: {
            /** Format: uuid */
            id: string;
            /** @description Locale của bản dịch đang hiển thị; khác locale yêu cầu là fallback (trang đặt noindex). */
            locale: string;
            name: string;
            description: string | null;
            slug: string;
            children: components["schemas"]["CategoryTreeNode"][];
        };
        CategoryAdminNode: {
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            parentId: string | null;
            /** Format: int32 */
            sortOrder: number;
            archived: boolean;
            /** Format: int64 */
            version: number;
            translations: components["schemas"]["CategoryTranslationDto"][];
            children: components["schemas"]["CategoryAdminNode"][];
        };
        CreateCategoryRequest: {
            /**
             * Format: uuid
             * @description Cha; null hoặc vắng = gốc.
             */
            parentId?: string | null;
            /** Format: int32 */
            sortOrder: number;
            translations: components["schemas"]["CategoryTranslationDto"][];
        };
        UpdateCategoryRequest: {
            /** Format: int32 */
            sortOrder: number;
            translations: components["schemas"]["CategoryTranslationDto"][];
            /** Format: int64 */
            version: number;
        };
        MoveCategoryRequest: {
            /**
             * Format: uuid
             * @description Cha mới; null hoặc vắng = lên gốc.
             */
            parentId?: string | null;
            /** Format: int64 */
            version: number;
        };
        TaxonTranslationDto: {
            locale: string;
            name: string;
            /** @description Mô tả; null hoặc vắng = không có. */
            description?: string | null;
            slug: string;
        };
        TaxonView: {
            /** Format: uuid */
            id: string;
            /** @description Locale của bản dịch đang hiển thị; khác locale yêu cầu là fallback (trang đặt noindex). */
            locale: string;
            name: string;
            description: string | null;
            slug: string;
        };
        TaxonAdminRow: {
            /** Format: uuid */
            id: string;
            /** Format: int32 */
            sortOrder: number;
            archived: boolean;
            /** Format: int64 */
            version: number;
            translations: components["schemas"]["TaxonTranslationDto"][];
        };
        CreateTaxonRequest: {
            /** Format: int32 */
            sortOrder: number;
            translations: components["schemas"]["TaxonTranslationDto"][];
        };
        UpdateTaxonRequest: {
            /** Format: int32 */
            sortOrder: number;
            translations: components["schemas"]["TaxonTranslationDto"][];
            /** Format: int64 */
            version: number;
        };
        LabelDto: {
            locale: string;
            label: string;
        };
        LocalizedTextDto: {
            locale: string;
            text: string;
        };
        AttributeValueDto: {
            code: string;
            labels: components["schemas"]["LabelDto"][];
        };
        AttributeDto: {
            code: string;
            /** @description text, number, boolean, select, multi_select. */
            dataType: string;
            /** @description Đơn vị, chỉ cho number; null hoặc vắng = không có. */
            unit?: string | null;
            required: boolean;
            /** @description Tạo biến thể (chỉ select). */
            variant: boolean;
            labels: components["schemas"]["LabelDto"][];
            /** @description Giá trị cho phép theo thứ tự; rỗng với kiểu không phải select/multi_select. */
            values: components["schemas"]["AttributeValueDto"][];
        };
        ProductTypeValueRow: {
            /** Format: uuid */
            id: string;
            code: string;
            labels: components["schemas"]["LabelDto"][];
        };
        ProductTypeAttributeRow: {
            /** Format: uuid */
            id: string;
            code: string;
            dataType: string;
            unit: string | null;
            required: boolean;
            variant: boolean;
            labels: components["schemas"]["LabelDto"][];
            values: components["schemas"]["ProductTypeValueRow"][];
        };
        ProductTypeAdminRow: {
            /** Format: uuid */
            id: string;
            code: string;
            /** Format: int32 */
            sortOrder: number;
            archived: boolean;
            /** Format: int64 */
            version: number;
            names: components["schemas"]["LabelDto"][];
            attributes: components["schemas"]["ProductTypeAttributeRow"][];
            requiresSafetyInfo: boolean;
            warnings: components["schemas"]["LocalizedTextDto"][];
        };
        CreateProductTypeRequest: {
            code: string;
            /** Format: int32 */
            sortOrder: number;
            names: components["schemas"]["LabelDto"][];
            attributes: components["schemas"]["AttributeDto"][];
        };
        UpdateProductTypeRequest: {
            /** Format: int32 */
            sortOrder: number;
            names: components["schemas"]["LabelDto"][];
            attributes: components["schemas"]["AttributeDto"][];
            /** Format: int64 */
            version: number;
        };
        SetProductTypeSafetyRequest: {
            requiresSafetyInfo: boolean;
            warnings: components["schemas"]["LocalizedTextDto"][];
            /** Format: int64 */
            version: number;
        };
        ProductTranslationDto: {
            locale: string;
            name: string;
            /** @description Mô tả; null hoặc vắng = không có. */
            description?: string | null;
            slug: string;
            /** @description Tiêu đề SEO; null hoặc vắng = dùng tên. */
            seoTitle?: string | null;
            seoDescription?: string | null;
        };
        ProductAttributeDto: {
            code: string;
            /** @description Một giá trị, trừ multi_select (một hoặc nhiều mã cho phép). Number trả dạng chuẩn hoá (bỏ số 0 thừa). */
            values: string[];
        };
        VariantOptionDto: {
            /** @description Mã thuộc tính tạo biến thể của nhóm. */
            code: string;
            /** @description Mã giá trị cho phép. */
            value: string;
        };
        VariantDataDto: {
            /** @description sku, lot, serial. */
            trackingMode: string;
            /** @description stock_only, made_to_order, stock_then_make. */
            supplyMethod: string;
            /**
             * Format: int32
             * @description Khối lượng (gram, > 0); null hoặc vắng = chưa có.
             */
            weightGrams?: number | null;
            /** Format: int32 */
            lengthMm?: number | null;
            /** Format: int32 */
            widthMm?: number | null;
            /** Format: int32 */
            heightMm?: number | null;
            /** @description Khoá object ảnh trong bucket catalog-files theo thứ tự hiển thị (tối đa 20). */
            images: string[];
        };
        ProductVariantDto: {
            /** Format: uuid */
            id: string;
            sku: string;
            options: components["schemas"]["VariantOptionDto"][];
            active: boolean;
            data: components["schemas"]["VariantDataDto"];
            /**
             * Format: int64
             * @description Giá bán hiện hành (VND); null = chưa đặt giá.
             */
            price: number | null;
        };
        ProductAdminDetail: {
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            productTypeId: string;
            /** Format: uuid */
            categoryId: string;
            /** @description draft, in_review, published, rejected, paused, archived. */
            status: string;
            /** Format: int64 */
            version: number;
            translations: components["schemas"]["ProductTranslationDto"][];
            attributes: components["schemas"]["ProductAttributeDto"][];
            taxonIds: string[];
            variants: components["schemas"]["ProductVariantDto"][];
        };
        CreateProductRequest: {
            /** Format: uuid */
            productTypeId: string;
            /** Format: uuid */
            categoryId: string;
            translations: components["schemas"]["ProductTranslationDto"][];
            attributes: components["schemas"]["ProductAttributeDto"][];
        };
        UpdateProductRequest: {
            /** Format: uuid */
            productTypeId: string;
            /** Format: uuid */
            categoryId: string;
            translations: components["schemas"]["ProductTranslationDto"][];
            attributes: components["schemas"]["ProductAttributeDto"][];
            /** Format: int64 */
            version: number;
        };
        SetProductTaxaRequest: {
            /** @description Trọn danh sách bộ sưu tập (hoặc thẻ) mới, tối đa 100; trùng được bỏ. */
            ids: string[];
        };
        AddVariantRequest: {
            /** @description 1..64 ký tự chữ/số ASCII, '.', '_', '-', bắt đầu bằng chữ hoặc số; lưu chữ hoa. */
            sku: string;
            options: components["schemas"]["VariantOptionDto"][];
            data: components["schemas"]["VariantDataDto"];
            /** Format: int64 */
            version: number;
        };
        UpdateVariantRequest: {
            data: components["schemas"]["VariantDataDto"];
            /** Format: int64 */
            version: number;
        };
        SetVariantActiveRequest: {
            active: boolean;
            /** Format: int64 */
            version: number;
        };
        SetVariantPriceRequest: {
            /**
             * Format: int64
             * @description Giá bán VND, 1..1000000000000.
             */
            price: number;
            /** Format: int64 */
            version: number;
        };
        SetVariantCostRequest: {
            /** Format: int64 */
            material: number;
            /** Format: int64 */
            machine: number;
            /** Format: int64 */
            labor: number;
            /** Format: int64 */
            parts: number;
            /** Format: int64 */
            postProcessing: number;
            /** Format: int64 */
            waste: number;
            /** Format: int64 */
            packaging: number;
            /** Format: int64 */
            version: number;
        };
        VariantCostView: {
            /** Format: int64 */
            material: number;
            /** Format: int64 */
            machine: number;
            /** Format: int64 */
            labor: number;
            /** Format: int64 */
            parts: number;
            /** Format: int64 */
            postProcessing: number;
            /** Format: int64 */
            waste: number;
            /** Format: int64 */
            packaging: number;
            /** Format: int64 */
            total: number;
        };
        VariantPriceView: {
            /** Format: uuid */
            variantId: string;
            /** Format: int64 */
            price: number;
        };
        VariantPriceHistoryRow: {
            /** Format: int64 */
            price: number;
            changedBy: string;
            /** Format: date-time */
            changedAt: string;
        };
        VariantSupplyView: {
            supplyMethod: string;
            /** Format: int32 */
            available: number;
            /** Format: int32 */
            fromStock: number;
            /** Format: int32 */
            toMake: number;
            /** Format: int32 */
            unavailable: number;
            /** @description in_stock, made_to_order, out_of_stock. */
            labels: string[];
        };
        ProductStatusChangeRow: {
            fromStatus: string;
            toStatus: string;
            actor: string;
            reason: string | null;
            /** Format: date-time */
            changedAt: string;
        };
        VersionRequest: {
            /** Format: int64 */
            version: number;
        };
        ReviewProductRequest: {
            /** @description Sản phẩm approve, reject, pause, resume, archive; bản sửa approve, reject. */
            action: string;
            /** @description Lý do (bắt buộc với reject/pause, tối đa 1000 ký tự); null hoặc vắng = không có. */
            reason?: string | null;
            /** Format: int64 */
            version: number;
        };
        ReviewItem: {
            /** Format: uuid */
            productId: string;
            /** Format: int64 */
            version: number;
        };
        ReviewProductsRequest: {
            action: string;
            reason?: string | null;
            /** @description 1..100 sản phẩm, không lặp. */
            items: components["schemas"]["ReviewItem"][];
        };
        ReviewItemResult: {
            /** Format: uuid */
            productId: string;
            succeeded: boolean;
            /** @description Mã lỗi ổn định; null khi thành công. */
            code: string | null;
            message: string | null;
            details: string[] | null;
        };
        SafetyClaimDto: {
            /** @description aquatic_safety, material. */
            kind: string;
            /**
             * Format: uuid
             * @description Upload tệp căn cứ (purpose evidence) đã đạt kiểm.
             */
            evidenceUploadId: string;
            statements: components["schemas"]["LocalizedTextDto"][];
        };
        ProductSafetyAdminView: {
            requiresSafetyInfo: boolean;
            warnings: components["schemas"]["LocalizedTextDto"][];
            usage: components["schemas"]["LocalizedTextDto"][];
            claims: components["schemas"]["SafetyClaimDto"][];
        };
        SetProductSafetyRequest: {
            usage: components["schemas"]["LocalizedTextDto"][];
            claims: components["schemas"]["SafetyClaimDto"][];
            /** Format: int64 */
            version: number;
        };
        PriceDiff: {
            /** Format: uuid */
            variantId: string;
            sku: string;
            /**
             * Format: int64
             * @description Giá đang bán; null = chưa có giá.
             */
            current: number | null;
            /** Format: int64 */
            proposed: number;
        };
        /** @description Khác biệt hồ sơ an toàn; null = bản sửa không đổi hồ sơ an toàn. */
        SafetyDiff: {
            currentUsage: components["schemas"]["LocalizedTextDto"][];
            proposedUsage: components["schemas"]["LocalizedTextDto"][];
            currentClaims: components["schemas"]["SafetyClaimDto"][];
            proposedClaims: components["schemas"]["SafetyClaimDto"][];
        } | null;
        ProductRevisionDiff: {
            /** Format: uuid */
            id: string;
            /** @description draft, in_review, rejected. */
            status: string;
            createdBy: string;
            rejectReason: string | null;
            /** Format: int64 */
            version: number;
            prices: components["schemas"]["PriceDiff"][];
            safety: components["schemas"]["SafetyDiff"];
        };
        ProductMediaDto: {
            /**
             * Format: uuid
             * @description Id media ở service content.
             */
            mediaId: string;
            /**
             * Format: uuid
             * @description Biến thể; null hoặc vắng = ảnh chung.
             */
            variantId?: string | null;
            alt: components["schemas"]["LocalizedTextDto"][];
        };
        ProductPreviewDto: {
            /** @description SHA-256 hex thường của asset đã tối ưu. */
            sha256: string;
            /** Format: uuid */
            variantId?: string | null;
        };
        ProductPreviewView: {
            /** @description Luôn catalog-preview. */
            bucket: string;
            /** @description preview/{sha256}.glb (không bao giờ là file in). */
            key: string;
            sha256: string;
            /** Format: uuid */
            variantId: string | null;
        };
        ProductMediaView: {
            /**
             * Format: int64
             * @description Phiên bản gửi lại khi sửa; 0 = chưa có media.
             */
            version: number;
            media: components["schemas"]["ProductMediaDto"][];
            previews: components["schemas"]["ProductPreviewView"][];
        };
        SetProductMediaRequest: {
            media: components["schemas"]["ProductMediaDto"][];
            /** Format: int64 */
            version: number;
        };
        SetProductPreviewsRequest: {
            previews: components["schemas"]["ProductPreviewDto"][];
            /** Format: int64 */
            version: number;
        };
        RequestUploadRequest: {
            fileName: string;
            /** @description File in model/stl, model/3mf, model/step; tệp căn cứ image/png, image/jpeg, application/pdf. */
            contentType: string;
            /**
             * Format: int64
             * @description Dung lượng (byte), tối đa 100 MiB; khác dung lượng thật thì bị từ chối khi kiểm.
             */
            size: number;
            /** @description print_file (mặc định, bucket catalog-files) hoặc evidence (bucket catalog-evidence). */
            purpose?: string | null;
        };
        UploadTicket: {
            /** Format: uuid */
            id: string;
            /** @description Presigned PUT vào quarantine/; PUT phải gửi header Content-Type bằng contentType. */
            url: string;
            contentType: string;
            /** Format: date-time */
            expiresAt: string;
        };
        FileUploadView: {
            /** Format: uuid */
            id: string;
            purpose: string;
            fileName: string;
            contentType: string;
            /** Format: int64 */
            size: number;
            /** @description pending, scanning, ready, rejected. */
            status: string;
            /** @description missing, size_mismatch, format_mismatch, infected. */
            rejectReason: string | null;
            sha256: string | null;
            /** Format: date-time */
            createdAt: string;
        };
        CreateDigitalFileRequest: {
            name: string;
            /** Format: uuid */
            uploadId: string;
            /**
             * Format: uuid
             * @description Biến thể của sản phẩm; null hoặc vắng = cả sản phẩm.
             */
            variantId?: string | null;
        };
        AddFileVersionRequest: {
            /** Format: uuid */
            uploadId: string;
            /** Format: int64 */
            version: number;
        };
        /** @description Hồ sơ nguồn và ba quyền tách riêng; null = chưa khai. */
        FileSourceDto: {
            /** @description own, commissioned, licensed, free. */
            kind: string;
            owner?: string | null;
            sourceUrl?: string | null;
            license?: string | null;
            /**
             * Format: uuid
             * @description Upload tệp căn cứ (purpose evidence) đã đạt kiểm do chính người gọi tải lên.
             */
            evidenceUploadId?: string | null;
            /**
             * Format: date
             * @description Hết hạn quyền (còn hiệu lực hết ngày này); null = vô thời hạn.
             */
            validUntil?: string | null;
            scope?: string | null;
            attribution?: string | null;
            printForSale: boolean;
            distributeFile: boolean;
            grantBuyerPrintForSale: boolean;
            shareAlike: boolean;
        } | null;
        /** @description Giấy phép bán kèm file; null = không bán/phân phối file. */
        SaleLicenseDto: {
            /** @description personal, commercial. */
            kind: string;
            forbidRedistribution: boolean;
            includeAttribution: boolean;
        } | null;
        SetFileRightsRequest: {
            source: components["schemas"]["FileSourceDto"];
            /** Format: int64 */
            version: number;
            license?: components["schemas"]["SaleLicenseDto"];
        };
        FileVersionView: {
            /** Format: int32 */
            number: number;
            /** Format: uuid */
            uploadId: string;
            sha256: string;
            /** Format: int64 */
            size: number;
            kind: string;
            fileName: string;
            createdBy: string;
            /** Format: date-time */
            createdAt: string;
        };
        DigitalFileView: {
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            productId: string;
            /** Format: uuid */
            variantId: string | null;
            name: string;
            /** Format: int64 */
            version: number;
            versions: components["schemas"]["FileVersionView"][];
            source: components["schemas"]["FileSourceDto"];
            license: components["schemas"]["SaleLicenseDto"];
        };
        PublicOptionView: {
            code: string;
            /** @description Nhãn theo chuỗi fallback; thiếu hết thì là mã. */
            label: string;
            /** @description Giá trị cho phép theo thứ tự. */
            values: components["schemas"]["PublicOptionValueView"][];
        };
        PublicSpecView: {
            code: string;
            /** @description Nhãn theo chuỗi fallback; thiếu hết thì là mã. */
            label: string;
            /** @description text, number, boolean, select, multi_select (shop dịch boolean "true"/"false"). */
            dataType: string;
            /** @description Đơn vị (chỉ number); null = không có. */
            unit: string | null;
            /** @description Giá trị hiển thị; select/multi_select đã đổi mã sang nhãn theo chuỗi fallback. */
            values: string[];
        };
        PublicOptionValueView: {
            code: string;
            /** @description Nhãn theo chuỗi fallback; thiếu hết thì là mã. */
            label: string;
        };
        PublicVariantView: {
            /** Format: uuid */
            id: string;
            sku: string;
            options: components["schemas"]["VariantOptionDto"][];
            /**
             * Format: int64
             * @description Giá bán hiện hành (VND); null = chưa đặt giá.
             */
            price: number | null;
            /** @description Có file in 3D gắn với biến thể hoặc cả sản phẩm (nhãn "có file"). */
            hasFile: boolean;
        };
        PublicMediaView: {
            /** Format: uuid */
            mediaId: string;
            /**
             * Format: uuid
             * @description Biến thể gắn ảnh; null = ảnh chung.
             */
            variantId: string | null;
            /** @description Alt theo chuỗi fallback của locale. */
            alt: string | null;
        };
        LocaleSlug: {
            locale: string;
            slug: string;
        };
        PublicSlug: {
            /** Format: uuid */
            id: string;
            locale: string;
            slug: string;
        };
        PublicProductView: {
            /** Format: uuid */
            id: string;
            /** @description Locale của bản dịch đang hiển thị; khác locale yêu cầu là fallback (trang đặt noindex). */
            locale: string;
            name: string;
            /** @description Nguyên văn, shop phải escape. */
            description: string | null;
            /** @description Slug theo locale; khác slug trong URL thì shop chuyển về slug này. */
            slug: string;
            seoTitle: string | null;
            seoDescription: string | null;
            /** Format: uuid */
            categoryId: string;
            taxonIds: string[];
            attributes: components["schemas"]["ProductAttributeDto"][];
            /** @description Thông số (thuộc tính mô tả có giá trị, không gồm thuộc tính tạo biến thể) theo thứ tự của nhóm, nhãn theo chuỗi fallback. */
            specs: components["schemas"]["PublicSpecView"][];
            /** @description Thuộc tính tạo biến thể của nhóm theo thứ tự, nhãn theo chuỗi fallback của locale (cho bộ chọn biến thể). */
            options: components["schemas"]["PublicOptionView"][];
            /** @description Biến thể đang hoạt động. */
            variants: components["schemas"]["PublicVariantView"][];
            media: components["schemas"]["PublicMediaView"][];
            /** @description Slug ở mọi locale có bản dịch (hreflang). */
            alternates: components["schemas"]["LocaleSlug"][];
        };
        SafetyClaimView: {
            kind: string;
            statement: string;
        };
        ProductSafetyView: {
            /** @description Cảnh báo chung của nhóm; null = không có. */
            warning: string | null;
            /** @description Thông tin sử dụng/an toàn; null = không có. */
            usage: string | null;
            claims: components["schemas"]["SafetyClaimView"][];
        };
        SearchHit: {
            /** Format: uuid */
            variantId: string;
            /** Format: uuid */
            productId: string;
            sku: string;
            /** @description Tên theo locale tìm. */
            name: string;
            /** @description Slug hiện hành của sản phẩm theo locale tìm (link trang sản phẩm). */
            slug: string;
            /** @description sku (SKU khớp chính xác), text (tên chứa cụm tìm hoặc duyệt danh mục), suggestion (gần đúng). */
            match: string;
            /**
             * Format: float
             * @description Độ giống tên 0..1.
             */
            score: number;
            /** Format: int64 */
            price: number | null;
        };
        CategoryFacet: {
            /** Format: uuid */
            categoryId: string;
            /** Format: int32 */
            count: number;
        };
        AttributeFacet: {
            /** Format: uuid */
            attributeId: string;
            value: string;
            /** Format: int32 */
            count: number;
        };
        FlagFacets: {
            /** Format: int32 */
            inStock: number;
            /** Format: int32 */
            needsPrint: number;
            /** Format: int32 */
            hasFile: number;
        };
        SearchFacets: {
            categories: components["schemas"]["CategoryFacet"][];
            attributes: components["schemas"]["AttributeFacet"][];
            flags: components["schemas"]["FlagFacets"];
        };
        Problem: {
            type: string;
            title: string;
            status: number;
            detail?: string;
            code?: string;
            errors?: string[];
        };
    };
    responses: {
        /** @description Id (UUID) của bản ghi mới (gửi lặp cùng Idempotency-Key trả lại Id lần đầu). */
        CreatedId: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": string;
            };
        };
        /** @description OK */
        TaxonViews: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["TaxonView"][];
            };
        };
        /** @description OK */
        TaxonAdminRows: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["TaxonAdminRow"][];
            };
        };
        /** @description Lỗi theo RFC 9457. */
        Problem: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
    };
    parameters: {
        Slug: string;
        Id: string;
        VariantId: string;
        /** @description Locale BCP 47 của request; vắng = vi. */
        Locale: string;
        /** @description Phiên bản lúc tải (optimistic concurrency). */
        Version: number;
        IdempotencyKey: string;
    };
    requestBodies: {
        CreateTaxon: {
            content: {
                "application/json": components["schemas"]["CreateTaxonRequest"];
            };
        };
        UpdateTaxon: {
            content: {
                "application/json": components["schemas"]["UpdateTaxonRequest"];
            };
        };
        SetProductTaxa: {
            content: {
                "application/json": components["schemas"]["SetProductTaxaRequest"];
            };
        };
        VersionBody: {
            content: {
                "application/json": components["schemas"]["VersionRequest"];
            };
        };
        ReviewBody: {
            content: {
                "application/json": components["schemas"]["ReviewProductRequest"];
            };
        };
    };
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    getCategoryTree: {
        parameters: {
            query?: {
                /** @description Locale BCP 47 của request; vắng = vi. */
                locale?: components["parameters"]["Locale"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryTreeNode"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listCategoryTree: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryAdminNode"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createCategory: {
        parameters: {
            query?: never;
            header: {
                "Idempotency-Key": components["parameters"]["IdempotencyKey"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateCategoryRequest"];
            };
        };
        responses: {
            200: components["responses"]["CreatedId"];
            default: components["responses"]["Problem"];
        };
    };
    updateCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateCategoryRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    archiveCategory: {
        parameters: {
            query: {
                /** @description Phiên bản lúc tải (optimistic concurrency). */
                version: components["parameters"]["Version"];
            };
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    moveCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MoveCategoryRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    getCollections: {
        parameters: {
            query?: {
                /** @description Locale BCP 47 của request; vắng = vi. */
                locale?: components["parameters"]["Locale"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["TaxonViews"];
            default: components["responses"]["Problem"];
        };
    };
    listCollections: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["TaxonAdminRows"];
            default: components["responses"]["Problem"];
        };
    };
    createCollection: {
        parameters: {
            query?: never;
            header: {
                "Idempotency-Key": components["parameters"]["IdempotencyKey"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: components["requestBodies"]["CreateTaxon"];
        responses: {
            200: components["responses"]["CreatedId"];
            default: components["responses"]["Problem"];
        };
    };
    updateCollection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: components["requestBodies"]["UpdateTaxon"];
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    archiveCollection: {
        parameters: {
            query: {
                /** @description Phiên bản lúc tải (optimistic concurrency). */
                version: components["parameters"]["Version"];
            };
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    getTags: {
        parameters: {
            query?: {
                /** @description Locale BCP 47 của request; vắng = vi. */
                locale?: components["parameters"]["Locale"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["TaxonViews"];
            default: components["responses"]["Problem"];
        };
    };
    listTags: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            200: components["responses"]["TaxonAdminRows"];
            default: components["responses"]["Problem"];
        };
    };
    createTag: {
        parameters: {
            query?: never;
            header: {
                "Idempotency-Key": components["parameters"]["IdempotencyKey"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: components["requestBodies"]["CreateTaxon"];
        responses: {
            200: components["responses"]["CreatedId"];
            default: components["responses"]["Problem"];
        };
    };
    updateTag: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: components["requestBodies"]["UpdateTaxon"];
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    archiveTag: {
        parameters: {
            query: {
                /** @description Phiên bản lúc tải (optimistic concurrency). */
                version: components["parameters"]["Version"];
            };
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    listProductTypes: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProductTypeAdminRow"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createProductType: {
        parameters: {
            query?: never;
            header: {
                "Idempotency-Key": components["parameters"]["IdempotencyKey"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateProductTypeRequest"];
            };
        };
        responses: {
            200: components["responses"]["CreatedId"];
            default: components["responses"]["Problem"];
        };
    };
    updateProductType: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateProductTypeRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    archiveProductType: {
        parameters: {
            query: {
                /** @description Phiên bản lúc tải (optimistic concurrency). */
                version: components["parameters"]["Version"];
            };
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    setProductTypeSafety: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetProductTypeSafetyRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    createProduct: {
        parameters: {
            query?: never;
            header: {
                "Idempotency-Key": components["parameters"]["IdempotencyKey"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateProductRequest"];
            };
        };
        responses: {
            200: components["responses"]["CreatedId"];
            default: components["responses"]["Problem"];
        };
    };
    reviewProducts: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReviewProductsRequest"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReviewItemResult"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getProduct: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProductAdminDetail"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    updateProduct: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateProductRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    setProductCollections: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: components["requestBodies"]["SetProductTaxa"];
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    setProductTags: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: components["requestBodies"]["SetProductTaxa"];
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    addVariant: {
        parameters: {
            query?: never;
            header: {
                "Idempotency-Key": components["parameters"]["IdempotencyKey"];
            };
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AddVariantRequest"];
            };
        };
        responses: {
            200: components["responses"]["CreatedId"];
            default: components["responses"]["Problem"];
        };
    };
    updateVariant: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                variantId: components["parameters"]["VariantId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateVariantRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    setVariantActive: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                variantId: components["parameters"]["VariantId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetVariantActiveRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    getVariantBarcode: {
        parameters: {
            query: {
                kind: "code128" | "qr";
            };
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                variantId: components["parameters"]["VariantId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "image/svg+xml": string;
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    setVariantPrice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                variantId: components["parameters"]["VariantId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetVariantPriceRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    getVariantPriceHistory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                variantId: components["parameters"]["VariantId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["VariantPriceHistoryRow"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getVariantCost: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                variantId: components["parameters"]["VariantId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["VariantCostView"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    setVariantCost: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
                variantId: components["parameters"]["VariantId"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetVariantCostRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    getProductStatusHistory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProductStatusChangeRow"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    submitProduct: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: components["requestBodies"]["VersionBody"];
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    reviewProduct: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: components["requestBodies"]["ReviewBody"];
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    getProductRevision: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProductRevisionDiff"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    submitProductRevision: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: components["requestBodies"]["VersionBody"];
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    reviewProductRevision: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: components["requestBodies"]["ReviewBody"];
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    getProductSafety: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProductSafetyAdminView"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    setProductSafety: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetProductSafetyRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    getProductMedia: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProductMediaView"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    setProductMedia: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetProductMediaRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    setProductPreviews: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetProductPreviewsRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    requestUpload: {
        parameters: {
            query?: never;
            header: {
                "Idempotency-Key": components["parameters"]["IdempotencyKey"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RequestUploadRequest"];
            };
        };
        responses: {
            /** @description Vé tải lên (gửi lặp cùng Idempotency-Key trả lại vé lần đầu). */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UploadTicket"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    completeUpload: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    getUpload: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["FileUploadView"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listProductFiles: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DigitalFileView"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createDigitalFile: {
        parameters: {
            query?: never;
            header: {
                "Idempotency-Key": components["parameters"]["IdempotencyKey"];
            };
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateDigitalFileRequest"];
            };
        };
        responses: {
            200: components["responses"]["CreatedId"];
            default: components["responses"]["Problem"];
        };
    };
    addFileVersion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AddFileVersionRequest"];
            };
        };
        responses: {
            /** @description Số phiên bản mới. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": number;
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    setFileRights: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SetFileRightsRequest"];
            };
        };
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    getVariantPrices: {
        parameters: {
            query: {
                ids: string[];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["VariantPriceView"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getVariantSupply: {
        parameters: {
            query?: {
                /** @description Số lượng; vắng = 1. */
                quantity?: number;
            };
            header?: never;
            path: {
                variantId: components["parameters"]["VariantId"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["VariantSupplyView"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getPublicProduct: {
        parameters: {
            query?: {
                /** @description Locale BCP 47 của request; vắng = vi. */
                locale?: components["parameters"]["Locale"];
            };
            header?: never;
            path: {
                slug: components["parameters"]["Slug"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PublicProductView"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getPublicProductSafety: {
        parameters: {
            query?: {
                /** @description Locale BCP 47 của request; vắng = vi. */
                locale?: components["parameters"]["Locale"];
            };
            header?: never;
            path: {
                id: components["parameters"]["Id"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProductSafetyView"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    searchCatalog: {
        parameters: {
            query?: {
                /** @description Cụm tìm (có/không dấu, hoa/thường); rỗng = chỉ lọc (trang danh mục). */
                q?: string;
                /** @description Locale BCP 47 của request; vắng = vi. */
                locale?: components["parameters"]["Locale"];
                /** @description Số kết quả tối đa; vắng = 20. */
                limit?: number;
                /** @description Danh mục, gồm cả sản phẩm của danh mục con chưa xóa (trang danh mục). */
                categoryId?: string;
                /** @description Bộ sưu tập hoặc thẻ chứa sản phẩm (trang bộ sưu tập). */
                taxonId?: string;
                minPrice?: number;
                maxPrice?: number;
                /** @description Thuộc tính lọc, đi cùng attributeValue. */
                attributeId?: string;
                attributeValue?: string;
                /** @description true = còn hàng có sẵn. */
                inStock?: boolean;
                /** @description true = cần in (made_to_order, stock_then_make). */
                needsPrint?: boolean;
                /** @description true = có file số. */
                hasFile?: boolean;
                /** @description Vắng = relevance; SKU khớp chính xác luôn đứng đầu. */
                sort?: "relevance" | "price_asc" | "price_desc" | "newest" | "bestseller" | "rating";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SearchHit"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    searchCatalogFacets: {
        parameters: {
            query?: {
                /** @description Cụm tìm (có/không dấu, hoa/thường); rỗng = chỉ lọc (trang danh mục). */
                q?: string;
                /** @description Locale BCP 47 của request; vắng = vi. */
                locale?: components["parameters"]["Locale"];
                /** @description Số kết quả tối đa; vắng = 20. */
                limit?: number;
                /** @description Danh mục, gồm cả sản phẩm của danh mục con chưa xóa (trang danh mục). */
                categoryId?: string;
                /** @description Bộ sưu tập hoặc thẻ chứa sản phẩm (trang bộ sưu tập). */
                taxonId?: string;
                minPrice?: number;
                maxPrice?: number;
                /** @description Thuộc tính lọc, đi cùng attributeValue. */
                attributeId?: string;
                attributeValue?: string;
                /** @description true = còn hàng có sẵn. */
                inStock?: boolean;
                /** @description true = cần in (made_to_order, stock_then_make). */
                needsPrint?: boolean;
                /** @description true = có file số. */
                hasFile?: boolean;
                /** @description Vắng = relevance; SKU khớp chính xác luôn đứng đầu. */
                sort?: "relevance" | "price_asc" | "price_desc" | "newest" | "bestseller" | "rating";
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SearchFacets"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    resolveSlugRedirect: {
        parameters: {
            query?: {
                /** @description Locale BCP 47 của request; vắng = vi. */
                locale?: components["parameters"]["Locale"];
            };
            header?: never;
            path: {
                kind: "product" | "category" | "collection" | "tag";
                slug: components["parameters"]["Slug"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["LocaleSlug"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listPublicSlugs: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                kind: "product" | "category" | "collection" | "tag";
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PublicSlug"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
}
