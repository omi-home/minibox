// File sinh bởi packages/api-clients/scripts/gen.mjs từ contracts/openapi/localization.yaml — không sửa tay.
export interface paths {
    "/messages/{locale}/{namespace}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Chuỗi đã xuất bản của namespace theo locale, đã áp chuỗi fallback (công khai, ETag/304). */
        get: operations["getPublishedMessages"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/locales": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Locale đang bật theo thứ tự hiển thị (công khai). */
        get: operations["listLocales"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/locales": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Mọi locale, kể cả đang tắt (cần quyền localization.locale.manage). */
        get: operations["listAllLocales"];
        put?: never;
        /** Thêm ngôn ngữ ở trạng thái tắt (cần quyền localization.locale.manage). */
        post: operations["createLocale"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/locales/{code}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Sửa tên, bật/tắt, thứ tự, fallback theo version đang có (cần quyền localization.locale.manage). */
        put: operations["updateLocale"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/currencies": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Tiền tệ hiển thị đang bật kèm tỷ giá hiện hành (công khai; giao dịch luôn VND). */
        get: operations["listCurrencies"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/messages": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Chuỗi (nháp và bản công khai) của namespace (cần quyền localization.message.manage). */
        get: operations["listMessages"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/messages/{namespace}/{key}/{locale}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** Tạo hoặc sửa bản nháp của một chuỗi (cần quyền localization.message.manage). */
        put: operations["saveMessageDraft"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/messages/{namespace}/{locale}/publish": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Xuất bản mọi bản nháp đang chờ của (namespace, locale) (cần quyền localization.message.publish). */
        post: operations["publishMessages"];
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
        CreateLocaleRequest: {
            code: string;
            name: string;
            /** Format: int32 */
            sortOrder: number;
            fallbackCode: string | null;
        };
        UpdateLocaleRequest: {
            name: string;
            enabled: boolean;
            /** Format: int32 */
            sortOrder: number;
            fallbackCode: string | null;
            /** Format: int64 */
            version: number;
        };
        SaveMessageDraftRequest: {
            text: string;
            /**
             * Format: int64
             * @description Phiên bản lúc tải khi sửa chuỗi đã có; null khi tạo mới.
             */
            version: number | null;
        };
        LocaleDto: {
            code: string;
            name: string;
            fallbackCode: string | null;
        };
        LocaleAdminDto: {
            code: string;
            name: string;
            enabled: boolean;
            /** Format: int32 */
            sortOrder: number;
            fallbackCode: string | null;
            /** Format: int64 */
            version: number;
        };
        CurrencyDto: {
            code: string;
            name: string;
            symbol: string;
            /** Format: int32 */
            minorUnit: number;
            /**
             * Format: double
             * @description Số đồng cho 1 đơn vị (VND = 1); null khi chưa có tỷ giá hiệu lực.
             */
            vndPerUnit: number | null;
            /** Format: date-time */
            rateEffectiveAt: string | null;
        };
        PublishedMessagesDto: {
            locale: string;
            namespace: string;
            messages: {
                [key: string]: string;
            };
        };
        PublishMessagesResult: {
            /** Format: int32 */
            published: number;
        };
        UiMessageDto: {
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
    parameters: never;
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    getPublishedMessages: {
        parameters: {
            query?: never;
            header?: {
                /** @description ETag đã có; trùng thì trả 304 không thân. */
                "If-None-Match"?: string;
            };
            path: {
                locale: string;
                namespace: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    /** @description ETag mạnh tính từ nội dung đã áp fallback. */
                    ETag?: string;
                    /** @description no-cache — được giữ bản sao nhưng phải hỏi lại bằng If-None-Match. */
                    "Cache-Control"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PublishedMessagesDto"];
                };
            };
            /** @description Not Modified */
            304: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            default: components["responses"]["Problem"];
        };
    };
    listLocales: {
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
                    "application/json": components["schemas"]["LocaleDto"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listAllLocales: {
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
                    "application/json": components["schemas"]["LocaleAdminDto"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    createLocale: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateLocaleRequest"];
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
    updateLocale: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                code: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateLocaleRequest"];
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
                    "application/json": components["schemas"]["CurrencyDto"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    listMessages: {
        parameters: {
            query: {
                namespace: string;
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
                    "application/json": components["schemas"]["UiMessageDto"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    saveMessageDraft: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                namespace: string;
                key: string;
                locale: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SaveMessageDraftRequest"];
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
    publishMessages: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                namespace: string;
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
                    "application/json": components["schemas"]["PublishMessagesResult"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
}
