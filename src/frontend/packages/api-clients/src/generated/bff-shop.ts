// File sinh bởi packages/api-clients/scripts/gen.mjs từ contracts/openapi/bff-shop.yaml — không sửa tay.
export interface paths {
    "/api/session": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Trạng thái phiên của khách (công khai; khách chưa đăng nhập vẫn 200). */
        get: operations["getSession"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/ui": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Locale của trang, các locale đang bật, chuỗi namespace shop đã xuất bản và provider đăng nhập đang bật (công khai). */
        get: operations["getUi"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/storefront": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Danh mục và bộ sưu tập đang hoạt động theo locale của trang, cho điều hướng và trang chủ shop (công khai). */
        get: operations["getStorefront"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/search": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Sản phẩm đang bán (published) theo bộ lọc của trang danh mục/bộ sưu tập, gom theo sản phẩm, kèm facet của catalog (công khai). Cần q, categoryId hoặc taxonId. */
        get: operations["searchProducts"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/products/{slug}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Trang sản phẩm published theo slug hiện hành ở locale của trang (công khai) — chi tiết, thuộc tính tạo biến thể, biến thể kèm giá và nhãn cung cấp, ảnh công khai, cảnh báo an toàn; 404 nếu không có. */
        get: operations["getProductPage"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/currencies": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Tiền tệ hiển thị đang bật kèm tỷ giá hiện hành, để shop hiện giá quy đổi ước tính (công khai; giao dịch luôn VND). */
        get: operations["listCurrencies"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/slugs/{kind}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Slug hiện hành ở mọi locale có bản dịch của mọi sản phẩm published/danh mục/bộ sưu tập công khai, cho sitemap và hreflang (công khai). */
        get: operations["listPublicSlugs"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/slug-redirects/{kind}/{slug}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Slug hiện hành của sản phẩm/danh mục/bộ sưu tập công khai từng dùng slug cũ, để shop chuyển hướng vĩnh viễn (công khai); 404 nếu không có. */
        get: operations["resolveSlugRedirect"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/register": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Đăng ký bằng email (hoặc tên đăng nhập) và mật khẩu; identity gửi mã xác minh qua email. */
        post: operations["register"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/verify-email": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Xác minh email bằng token của link hoặc email + mã. */
        post: operations["verifyEmail"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/resend-email": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Gửi lại mã xác minh email. */
        post: operations["resendEmailVerification"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/login": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Đăng nhập bằng mật khẩu; khách đã bật MFA chỉ nhận phiên chờ MFA. Đang chờ liên kết Google/Facebook thì liên kết sau khi đăng nhập đủ. */
        post: operations["login"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/mfa": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Nhập mã MFA cho phiên đang chờ MFA (phiên đã đăng nhập đủ hoặc không có phiên → 401). */
        post: operations["verifyMfa"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/link-code": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Gửi mã liên kết tới email của tài khoản có sẵn; link token lấy từ cookie liên kết (thiếu → 400 oauth_state). */
        post: operations["requestLinkCode"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/link-verify": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Nhập mã liên kết; identity liên kết và mở phiên tài khoản có sẵn, BFF xoá cookie liên kết. */
        post: operations["verifyLink"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/forgot-password": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Gửi link đặt lại mật khẩu qua email. */
        post: operations["forgotPassword"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/reset-password": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Đặt mật khẩu mới bằng token của link trong email. */
        post: operations["resetPassword"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/logout": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Thu hồi phiên ở identity (lỗi vẫn bỏ qua) và xoá cookie. */
        post: operations["logout"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/oauth/fake": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Trang provider giả cho dev/e2e (chỉ khi bật SHOP_OAUTH_FAKE); hỏi email rồi chuyển về callback với code giả. */
        get: operations["fakeOAuthProvider"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/oauth/{provider}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Bắt đầu đăng nhập Google/Facebook (PKCE S256 + state trong cookie mã hoá 10 phút), chuyển sang trang đồng ý của provider. */
        get: operations["startOAuth"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/oauth/{provider}/callback": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Provider chuyển về; BFF kiểm state, gửi code + verifier cho identity, ghi phiên rồi về trang chủ/MFA, hoặc sang trang liên kết khi email đã có tài khoản; lỗi về /login?error=<mã>. */
        get: operations["finishOAuth"];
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
        /** @enum {string} */
        SocialProvider: "google" | "facebook";
        Session: {
            /**
             * @description anonymous = chưa đăng nhập; mfa_pending = mới qua mật khẩu, chờ nhập mã MFA (chưa coi là đăng nhập); signed_in = đăng nhập đủ.
             * @enum {string}
             */
            status: "anonymous" | "mfa_pending" | "signed_in";
            /** @description Provider của yêu cầu liên kết đang chờ (cookie liên kết còn hạn), null khi không có. */
            linkProvider: components["schemas"]["SocialProvider"] | null;
        };
        Storefront: {
            /** @description Cây danh mục theo thứ tự hiển thị của catalog. */
            categories: components["schemas"]["StorefrontCategory"][];
            collections: components["schemas"]["StorefrontTaxon"][];
        };
        StorefrontTaxon: {
            id: string;
            /** @description Locale của bản dịch đang hiển thị; khác locale của trang là fallback. */
            locale: string;
            name: string;
            description: string | null;
            slug: string;
        };
        StorefrontCategory: components["schemas"]["StorefrontTaxon"] & {
            children: components["schemas"]["StorefrontCategory"][];
        };
        SearchResults: {
            /** @description Theo thứ tự của catalog (sản phẩm đứng ở vị trí biến thể đầu tiên của nó), tối đa 50 biến thể. */
            products: components["schemas"]["ProductCard"][];
            facets: components["schemas"]["SearchFacets"];
        };
        ProductCard: {
            id: string;
            /** @description Slug hiện hành theo locale của trang. */
            slug: string;
            name: string;
            /**
             * Format: int64
             * @description Giá thấp nhất (VND) trong các biến thể khớp; null khi chưa có giá.
             */
            price: number | null;
            /**
             * Format: int32
             * @description Số biến thể khớp bộ lọc.
             */
            variantCount: number;
        };
        /** @description Số biến thể (không phải sản phẩm) trên đúng tập đã lọc. */
        SearchFacets: {
            categories: components["schemas"]["CategoryFacet"][];
            /** Format: int32 */
            inStock: number;
            /** Format: int32 */
            needsPrint: number;
            /** Format: int32 */
            hasFile: number;
        };
        CategoryFacet: {
            categoryId: string;
            /** Format: int32 */
            count: number;
        };
        ProductPage: {
            id: string;
            /** @description Locale của bản dịch đang hiện; khác locale của trang là fallback (trang đặt noindex). */
            locale: string;
            name: string;
            /** @description Nguyên văn, shop hiển thị dạng text (escape). */
            description: string | null;
            /** @description Slug hiện hành theo locale; khác slug trong URL thì shop chuyển về slug này. */
            slug: string;
            categoryId: string;
            taxonIds: string[];
            /** @description Thuộc tính tạo biến thể theo thứ tự, nhãn theo locale. */
            options: components["schemas"]["ProductOption"][];
            /** @description Thông số (thuộc tính mô tả có giá trị) theo thứ tự của nhóm, nhãn theo locale. */
            specs: components["schemas"]["ProductSpec"][];
            /** @description Biến thể đang bán. */
            variants: components["schemas"]["ProductVariant"][];
            /** @description Ảnh công khai đã xử lý xong theo thứ tự bộ ảnh. */
            images: components["schemas"]["ProductImage"][];
            safety: components["schemas"]["ProductSafety"];
            /** @description Slug ở mọi locale có bản dịch. */
            alternates: components["schemas"]["LocaleSlug"][];
        };
        ProductOption: {
            code: string;
            label: string;
            values: components["schemas"]["ProductOptionValue"][];
        };
        ProductSpec: {
            label: string;
            /** @description text, number, boolean ("true"/"false", shop dịch), select, multi_select (giá trị đã là nhãn). */
            dataType: string;
            /** @description Đơn vị (chỉ number); null = không có. */
            unit: string | null;
            values: string[];
        };
        ProductOptionValue: {
            code: string;
            label: string;
        };
        ProductVariant: {
            id: string;
            sku: string;
            /** @description Mã thuộc tính → mã giá trị của biến thể. */
            options: {
                [key: string]: string;
            };
            /**
             * Format: int64
             * @description Giá VND; null = chưa có giá (không mua được).
             */
            price: number | null;
            /** @description Có file in 3D. */
            hasFile: boolean;
            /** @description Nhãn cung cấp với số lượng 1 (in_stock, made_to_order, out_of_stock). */
            labels: string[];
        };
        ProductImage: {
            /** @description Biến thể gắn ảnh; null = ảnh chung. */
            variantId: string | null;
            alt: string | null;
            /** Format: int32 */
            width: number;
            /** Format: int32 */
            height: number;
            /** @description Các bản theo chiều rộng tăng dần. */
            renditions: components["schemas"]["ImageRendition"][];
        };
        ImageRendition: {
            /** Format: int32 */
            width: number;
            /** @description avif, webp hoặc jpeg. */
            format: string;
            /** @description /media/{sha256}.{đuôi} (Caddy phục vụ). */
            path: string;
        };
        ProductSafety: {
            warning: string | null;
            usage: string | null;
            claims: components["schemas"]["SafetyClaim"][];
        };
        SafetyClaim: {
            kind: string;
            statement: string;
        };
        Currency: {
            code: string;
            name: string;
            symbol: string;
            /** Format: int32 */
            minorUnit: number;
            /**
             * Format: double
             * @description Số đồng cho 1 đơn vị; null = chưa có tỷ giá (không quy đổi).
             */
            vndPerUnit: number | null;
        };
        LocaleSlug: {
            locale: string;
            slug: string;
        };
        /** @description Slug hiện hành của đối tượng `id` ở một locale có bản dịch. */
        PublicSlug: {
            /** Format: uuid */
            id: string;
            locale: string;
            slug: string;
        };
        LocaleOption: {
            code: string;
            name: string;
        };
        Ui: {
            /** @description Locale hiển thị của trang - tiền tố URL nếu đang bật, không thì vi. */
            locale: string;
            locales: components["schemas"]["LocaleOption"][];
            /** @description Chuỗi namespace shop đã xuất bản của locale (đã áp fallback). */
            messages: {
                [key: string]: string;
            };
            /** @description Provider đăng nhập xã hội đang bật, theo thứ tự hiển thị. */
            socialProviders: components["schemas"]["SocialProvider"][];
        };
        RegisterRequest: {
            email?: string | null;
            username?: string | null;
            password: string;
        };
        VerifyEmailRequest: {
            email?: string | null;
            code?: string | null;
            token?: string | null;
        };
        EmailRequest: {
            email: string;
        };
        LoginRequest: {
            identifier: string;
            password: string;
        };
        CodeRequest: {
            code: string;
        };
        ResetPasswordRequest: {
            token: string;
            password: string;
        };
        LoginResult: {
            /** @description true = tài khoản đã bật MFA, phiên chỉ dùng để nhập mã ở /api/auth/mfa. */
            mfaRequired: boolean;
            /** @description Có khi đang chờ liên kết Google/Facebook - true nếu liên kết thành công sau lần đăng nhập đủ này. */
            linked?: boolean;
        };
        Problem: {
            type: string;
            title: string;
            status: number;
            detail?: string;
            code: string;
        };
    };
    responses: {
        /** @description Lỗi theo RFC 9457, detail đã dịch theo locale. */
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
        /** @description Tiền tố `/<locale>/` trên URL của trang như `/api/ui`; bỏ trống là trang `vi` ở gốc. */
        PageLocale: string;
        Provider: string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    getSession: {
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
                    "application/json": components["schemas"]["Session"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getUi: {
        parameters: {
            query?: {
                /** @description Tiền tố `/<locale>/` trên URL của trang (SEO §6.6, một URL một ngôn ngữ); bỏ trống là trang `vi` ở gốc. */
                locale?: string;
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
                    "application/json": components["schemas"]["Ui"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getStorefront: {
        parameters: {
            query?: {
                /** @description Tiền tố `/<locale>/` trên URL của trang như `/api/ui`; bỏ trống là trang `vi` ở gốc. */
                locale?: string;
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
                    "application/json": components["schemas"]["Storefront"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    searchProducts: {
        parameters: {
            query?: {
                /** @description Tiền tố `/<locale>/` trên URL của trang như `/api/ui`; bỏ trống là trang `vi` ở gốc. */
                locale?: components["parameters"]["PageLocale"];
                q?: string;
                /** @description Danh mục, gồm cả danh mục con. */
                categoryId?: string;
                /** @description Bộ sưu tập chứa sản phẩm. */
                taxonId?: string;
                minPrice?: number;
                maxPrice?: number;
                inStock?: boolean;
                needsPrint?: boolean;
                hasFile?: boolean;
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
                    "application/json": components["schemas"]["SearchResults"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getProductPage: {
        parameters: {
            query?: {
                /** @description Tiền tố `/<locale>/` trên URL của trang như `/api/ui`; bỏ trống là trang `vi` ở gốc. */
                locale?: components["parameters"]["PageLocale"];
            };
            header?: never;
            path: {
                slug: string;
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
                    "application/json": components["schemas"]["ProductPage"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listCurrencies: {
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
                    "application/json": components["schemas"]["Currency"][];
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
                kind: "product" | "category" | "collection";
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
    resolveSlugRedirect: {
        parameters: {
            query?: {
                /** @description Tiền tố `/<locale>/` trên URL của trang như `/api/ui`; bỏ trống là trang `vi` ở gốc. */
                locale?: components["parameters"]["PageLocale"];
            };
            header?: never;
            path: {
                kind: "product" | "category" | "collection";
                slug: string;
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
    register: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RegisterRequest"];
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
    verifyEmail: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["VerifyEmailRequest"];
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
    resendEmailVerification: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["EmailRequest"];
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
    login: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["LoginRequest"];
            };
        };
        responses: {
            /** @description Đặt cookie phiên. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["LoginResult"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    verifyMfa: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CodeRequest"];
            };
        };
        responses: {
            /** @description Đặt cookie phiên mới. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["LoginResult"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    requestLinkCode: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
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
    verifyLink: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CodeRequest"];
            };
        };
        responses: {
            /** @description Đặt cookie phiên. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["LoginResult"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    forgotPassword: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["EmailRequest"];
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
    resetPassword: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ResetPasswordRequest"];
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
    logout: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Xoá cookie phiên. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    fakeOAuthProvider: {
        parameters: {
            query?: {
                redirect_uri?: string;
                state?: string;
                code_challenge?: string;
                email?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Form nhập email. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "text/html": string;
                };
            };
            /** @description Chuyển về callback của shop. */
            303: {
                headers: {
                    Location: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    startOAuth: {
        parameters: {
            query?: {
                /** @description Locale trang khách đang xem, để quay về đúng ngôn ngữ. */
                locale?: string;
            };
            header?: never;
            path: {
                provider: components["parameters"]["Provider"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Chuyển tới provider. */
            302: {
                headers: {
                    Location: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    finishOAuth: {
        parameters: {
            query?: {
                code?: string;
                state?: string;
            };
            header?: never;
            path: {
                provider: components["parameters"]["Provider"];
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Về trang của shop. */
            303: {
                headers: {
                    Location: string;
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
}
