// File sinh bởi packages/api-clients/scripts/gen.mjs từ contracts/openapi/bff-admin.yaml — không sửa tay.
export interface paths {
    "/api/session": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Phiên hiện tại (đã làm mới token nếu sắp hết hạn); 401 khi chưa đăng nhập. */
        get: operations["getSession"];
        put?: never;
        post?: never;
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
        /** Đăng nhập bằng mật khẩu, mở phiên pwd; nhân viên còn phải qua /api/auth/mfa. */
        post: operations["login"];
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
    "/api/auth/mfa": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Xác minh MFA (bước hai hoặc xác thực lại khi gặp step_up_required); phiên cũ bị thay. */
        post: operations["verifyMfa"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/mfa/enroll": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Bắt đầu đăng ký MFA cho phiên vừa qua mật khẩu (secret mới thay secret đang chờ). */
        post: operations["beginMfaEnrollment"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/auth/mfa/enroll/confirm": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Bật MFA bằng mã đầu tiên; trả bộ mã khôi phục (chỉ một lần). */
        post: operations["confirmMfaEnrollment"];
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
        /** Locale của request, các locale đang bật và chuỗi giao diện namespace admin đã xuất bản (công khai). */
        get: operations["getUi"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/settings/translations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Màn bản dịch — chuỗi (nháp và công khai) của namespace và các locale làm cột (cần localization.message.manage). */
        get: operations["getTranslations"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/settings/translations/{namespace}/{key}/{locale}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Tạo hoặc sửa bản nháp một chuỗi theo version lúc tải. */
        put: operations["saveTranslationDraft"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/settings/translations/{namespace}/{locale}/publish": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Xuất bản mọi bản nháp của (namespace, locale); BFF bỏ cache chuỗi của namespace. */
        post: operations["publishTranslations"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/settings/languages": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Màn ngôn ngữ — mọi locale (cần localization.locale.manage) kèm chuỗi của mọi namespace để đếm key thiếu (null khi không có quyền xem bản dịch). */
        get: operations["getLanguages"];
        put?: never;
        /** Thêm ngôn ngữ ở trạng thái tắt. */
        post: operations["createLanguage"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/settings/languages/{code}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Sửa tên, bật/tắt, thứ tự, fallback theo version lúc tải. */
        put: operations["updateLanguage"];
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
        /**
         * @description Nhóm chuỗi admin quản lý được (mỗi BFF nạp một namespace).
         * @enum {string}
         */
        Namespace: "admin" | "shop";
        Session: {
            /** @description amr của phiên (pwd, mfa…); thiếu mfa thì nhân viên chỉ vào được màn MFA. */
            authMethods: string[];
            /** @description Mã quyền gom theo phạm vi ("*", "wh:2", "farm:1") lấy từ access token, chỉ để lọc menu (API tự kiểm quyền). */
            permissions: {
                [key: string]: string[];
            };
        };
        LoginRequest: {
            identifier: string;
            password: string;
        };
        CodeRequest: {
            code: string;
        };
        MfaEnrollment: {
            secret: string;
            otpauthUri: string;
        };
        RecoveryCodes: {
            recoveryCodes: string[];
        };
        LocaleOption: {
            code: string;
            name: string;
        };
        Ui: {
            locale: string;
            locales: components["schemas"]["LocaleOption"][];
            messages: {
                [key: string]: string;
            };
        };
        TranslationLocale: {
            code: string;
            name: string;
            enabled: boolean;
        };
        UiMessage: {
            /** Format: uuid */
            id: string;
            namespace: string;
            key: string;
            locale: string;
            draftText: string;
            publishedText: string | null;
            /** Format: date-time */
            publishedAt: string | null;
            /** Format: date-time */
            updatedAt: string;
            /** Format: int64 */
            version: number;
        };
        Translations: {
            /** @description Mọi locale nếu có quyền quản lý ngôn ngữ, không thì các locale đang bật. */
            locales: components["schemas"]["TranslationLocale"][];
            messages: components["schemas"]["UiMessage"][];
        };
        SaveDraftRequest: {
            text: string;
            /**
             * Format: int64
             * @description Phiên bản lúc tải; null khi tạo mới.
             */
            version: number | null;
        };
        PublishResult: {
            /** Format: int32 */
            published: number;
        };
        Language: {
            code: string;
            name: string;
            enabled: boolean;
            /** Format: int32 */
            sortOrder: number;
            fallbackCode: string | null;
            /** Format: int64 */
            version: number;
        };
        Languages: {
            locales: components["schemas"]["Language"][];
            /** @description Chuỗi của mọi namespace; null khi người gọi không có quyền xem bản dịch. */
            messages: components["schemas"]["UiMessage"][] | null;
        };
        CreateLanguageRequest: {
            code: string;
            name: string;
            /** Format: int32 */
            sortOrder: number;
            fallbackCode: string | null;
        };
        UpdateLanguageRequest: {
            name: string;
            enabled: boolean;
            /** Format: int32 */
            sortOrder: number;
            fallbackCode: string | null;
            /** Format: int64 */
            version: number;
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
        /** @description Khoá chống ghi lặp gửi tiếp cho service; thiếu thì BFF sinh mới. */
        IdempotencyKey: string;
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
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    beginMfaEnrollment: {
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
                    "application/json": components["schemas"]["MfaEnrollment"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    confirmMfaEnrollment: {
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
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RecoveryCodes"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getUi: {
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
                    "application/json": components["schemas"]["Ui"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getTranslations: {
        parameters: {
            query: {
                namespace: components["schemas"]["Namespace"];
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
                    "application/json": components["schemas"]["Translations"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    saveTranslationDraft: {
        parameters: {
            query?: never;
            header?: {
                /** @description Khoá chống ghi lặp gửi tiếp cho service; thiếu thì BFF sinh mới. */
                "Idempotency-Key"?: components["parameters"]["IdempotencyKey"];
            };
            path: {
                namespace: components["schemas"]["Namespace"];
                key: string;
                locale: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SaveDraftRequest"];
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
    publishTranslations: {
        parameters: {
            query?: never;
            header?: {
                /** @description Khoá chống ghi lặp gửi tiếp cho service; thiếu thì BFF sinh mới. */
                "Idempotency-Key"?: components["parameters"]["IdempotencyKey"];
            };
            path: {
                namespace: components["schemas"]["Namespace"];
                locale: string;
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
                    "application/json": components["schemas"]["PublishResult"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    getLanguages: {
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
                    "application/json": components["schemas"]["Languages"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createLanguage: {
        parameters: {
            query?: never;
            header?: {
                /** @description Khoá chống ghi lặp gửi tiếp cho service; thiếu thì BFF sinh mới. */
                "Idempotency-Key"?: components["parameters"]["IdempotencyKey"];
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateLanguageRequest"];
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
    updateLanguage: {
        parameters: {
            query?: never;
            header?: {
                /** @description Khoá chống ghi lặp gửi tiếp cho service; thiếu thì BFF sinh mới. */
                "Idempotency-Key"?: components["parameters"]["IdempotencyKey"];
            };
            path: {
                code: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateLanguageRequest"];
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
}
