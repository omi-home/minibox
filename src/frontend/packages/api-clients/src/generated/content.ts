// File sinh bởi packages/api-clients/scripts/gen.mjs từ contracts/openapi/content.yaml — không sửa tay.
export interface paths {
    "/media": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Các bản công khai của ảnh đã xử lý xong theo id (công khai; id không có hoặc chưa ready bị bỏ qua). */
        get: operations["listPublicMedia"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/media": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Xin presigned PUT vào quarantine/ cho ảnh công khai (cần quyền content.media.manage); client PUT xong gọi /complete. */
        post: operations["requestMediaUpload"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/media/{id}/complete": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Báo đã PUT xong; ảnh chuyển sang kiểm + xử lý chạy nền (cần quyền content.media.manage). Gọi lặp an toàn khi đang xử lý. */
        post: operations["completeMediaUpload"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/media/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** Trạng thái và các bản công khai của ảnh (cần quyền content.media.manage). */
        get: operations["getMediaImage"];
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
        RequestMediaUploadRequest: {
            fileName: string;
            /** @description image/png, image/jpeg hoặc image/webp. */
            contentType: string;
            /**
             * Format: int64
             * @description Dung lượng (byte), tối đa 20 MiB; khác dung lượng thật thì bị từ chối khi kiểm.
             */
            size: number;
        };
        MediaUploadTicket: {
            /** Format: uuid */
            id: string;
            /**
             * Format: uri
             * @description Presigned PUT vào quarantine/ của bucket content-media; PUT phải gửi header Content-Type bằng contentType.
             */
            url: string;
            contentType: string;
            /** Format: date-time */
            expiresAt: string;
        };
        MediaImageView: {
            /** Format: uuid */
            id: string;
            fileName: string;
            /** @description pending, processing, ready, rejected. */
            status: string;
            rejectReason: string | null;
            /** Format: int32 */
            width: number | null;
            /** Format: int32 */
            height: number | null;
            /** @description Các bản công khai theo chiều rộng tăng dần (rỗng khi chưa ready). */
            renditions: components["schemas"]["MediaRenditionView"][];
        };
        PublicMediaView: {
            /** Format: uuid */
            id: string;
            /** Format: int32 */
            width: number;
            /** Format: int32 */
            height: number;
            /** @description Các bản công khai theo chiều rộng tăng dần. */
            renditions: components["schemas"]["MediaRenditionView"][];
        };
        MediaRenditionView: {
            /** Format: int32 */
            width: number;
            /** Format: int32 */
            height: number;
            /** @description avif, webp hoặc jpeg. */
            format: string;
            /** @description Đường dẫn công khai qua Caddy, /media/{sha256}.{đuôi}. */
            path: string;
            /** Format: int64 */
            size: number;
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
    parameters: {
        Id: string;
        IdempotencyKey: string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    listPublicMedia: {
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
                    "application/json": components["schemas"]["PublicMediaView"][];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    requestMediaUpload: {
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
                "application/json": components["schemas"]["RequestMediaUploadRequest"];
            };
        };
        responses: {
            /** @description Vé tải lên (gửi lặp cùng Idempotency-Key trả lại vé lần đầu). */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MediaUploadTicket"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
    completeMediaUpload: {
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
    getMediaImage: {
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
                    "application/json": components["schemas"]["MediaImageView"];
                };
            };
            default: components["responses"]["Problem"];
        };
    };
}
