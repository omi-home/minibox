// File sinh bởi packages/api-clients/scripts/gen.mjs từ contracts/openapi/catalog.json — không sửa tay.
export interface paths {
    "/admin/products/{productId}/collections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    productId: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["SetProductTaxaRequest"];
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
            };
        };
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/admin/products/{productId}/tags": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    productId: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["SetProductTaxaRequest"];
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
            };
        };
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
        get: {
            parameters: {
                query?: {
                    ids?: string[];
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
            };
        };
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
        get: {
            parameters: {
                query?: {
                    quantity?: number | string;
                };
                header?: never;
                path: {
                    variantId: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: {
                    locale?: string;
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
                        "application/json": components["schemas"]["PublicProductView"];
                    };
                };
            };
        };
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
        get: {
            parameters: {
                query?: {
                    locale?: string;
                };
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: {
                    q?: string;
                    locale?: string;
                    limit?: number | string;
                    categoryId?: string;
                    minPrice?: number | string;
                    maxPrice?: number | string;
                    attributeId?: string;
                    attributeValue?: string;
                    inStock?: boolean;
                    needsPrint?: boolean;
                    hasFile?: boolean;
                    sort?: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: {
                    q?: string;
                    locale?: string;
                    limit?: number | string;
                    categoryId?: string;
                    minPrice?: number | string;
                    maxPrice?: number | string;
                    attributeId?: string;
                    attributeValue?: string;
                    inStock?: boolean;
                    needsPrint?: boolean;
                    hasFile?: boolean;
                    sort?: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: {
                    locale?: string;
                };
                header?: never;
                path: {
                    kind: string;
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
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/categories": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get: {
            parameters: {
                query?: {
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
                        "application/json": components["schemas"]["CategoryTreeNode"][];
                    };
                };
            };
        };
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
        get: {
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
            };
        };
        put?: never;
        post: {
            parameters: {
                query?: never;
                header: {
                    "Idempotency-Key": string;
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
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": string;
                    };
                };
            };
        };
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
        post?: never;
        delete: {
            parameters: {
                query: {
                    version: number | string;
                };
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: {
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
                        "application/json": components["schemas"]["TaxonView"][];
                    };
                };
            };
        };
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
        get: {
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
                        "application/json": components["schemas"]["TaxonAdminRow"][];
                    };
                };
            };
        };
        put?: never;
        post: {
            parameters: {
                query?: never;
                header: {
                    "Idempotency-Key": string;
                };
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["CreateTaxonRequest"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": string;
                    };
                };
            };
        };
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["UpdateTaxonRequest"];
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
            };
        };
        post?: never;
        delete: {
            parameters: {
                query: {
                    version: number | string;
                };
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: {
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
                        "application/json": components["schemas"]["TaxonView"][];
                    };
                };
            };
        };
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
        get: {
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
                        "application/json": components["schemas"]["TaxonAdminRow"][];
                    };
                };
            };
        };
        put?: never;
        post: {
            parameters: {
                query?: never;
                header: {
                    "Idempotency-Key": string;
                };
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["CreateTaxonRequest"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": string;
                    };
                };
            };
        };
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["UpdateTaxonRequest"];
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
            };
        };
        post?: never;
        delete: {
            parameters: {
                query: {
                    version: number | string;
                };
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        get: {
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
            };
        };
        put?: never;
        post: {
            parameters: {
                query?: never;
                header: {
                    "Idempotency-Key": string;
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
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": string;
                    };
                };
            };
        };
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
        post?: never;
        delete: {
            parameters: {
                query: {
                    version: number | string;
                };
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        post: {
            parameters: {
                query?: never;
                header: {
                    "Idempotency-Key": string;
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
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": string;
                    };
                };
            };
        };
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
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        post: {
            parameters: {
                query?: never;
                header: {
                    "Idempotency-Key": string;
                };
                path: {
                    id: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["AddVariantRequest"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": string;
                    };
                };
            };
        };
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                    variantId: string;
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
            };
        };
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                    variantId: string;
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
            };
        };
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
        get: {
            parameters: {
                query: {
                    kind: string;
                };
                header?: never;
                path: {
                    id: string;
                    variantId: string;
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
            };
        };
        put?: never;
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
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
        put?: never;
        post?: never;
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
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        post: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["SubmitProductRequest"];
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
            };
        };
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
        post: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["ReviewProductRequest"];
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
            };
        };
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
        post: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["SubmitProductRequest"];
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
            };
        };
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
        post: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["ReviewProductRequest"];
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
            };
        };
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
        post: {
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
            };
        };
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                    variantId: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                    variantId: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                    variantId: string;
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
            };
        };
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                    variantId: string;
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
            };
        };
        post?: never;
        delete?: never;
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
        post?: never;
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
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        post: {
            parameters: {
                query?: never;
                header: {
                    "Idempotency-Key": string;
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
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["UploadTicket"];
                    };
                };
            };
        };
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
        post: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
        put?: never;
        post: {
            parameters: {
                query?: never;
                header: {
                    "Idempotency-Key": string;
                };
                path: {
                    id: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["CreateDigitalFileRequest"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": string;
                    };
                };
            };
        };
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
        post: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["AddFileVersionRequest"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": number | string;
                    };
                };
            };
        };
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
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    id: string;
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
            };
        };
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
        AddFileVersionRequest: {
            /** Format: uuid */
            uploadId: string;
            /** Format: int64 */
            version: number | string;
        };
        AddVariantRequest: {
            sku: string;
            options: components["schemas"]["VariantOptionDto"][];
            data: components["schemas"]["VariantDataDto"];
            /** Format: int64 */
            version: number | string;
        };
        AttributeDto: {
            code: string;
            dataType: string;
            unit: null | string;
            required: boolean;
            variant: boolean;
            labels: components["schemas"]["LabelDto"][];
            values: components["schemas"]["AttributeValueDto"][];
        };
        AttributeFacet: {
            /** Format: uuid */
            attributeId: string;
            value: string;
            /** Format: int32 */
            count: number | string;
        };
        AttributeValueDto: {
            code: string;
            labels: components["schemas"]["LabelDto"][];
        };
        CategoryAdminNode: {
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            parentId: null | string;
            /** Format: int32 */
            sortOrder: number | string;
            archived: boolean;
            /** Format: int64 */
            version: number | string;
            translations: components["schemas"]["CategoryTranslationDto"][];
            children: components["schemas"]["CategoryAdminNode"][];
        };
        CategoryFacet: {
            /** Format: uuid */
            categoryId: string;
            /** Format: int32 */
            count: number | string;
        };
        CategoryTranslationDto: {
            locale: string;
            name: string;
            description: null | string;
            slug: string;
        };
        CategoryTreeNode: {
            /** Format: uuid */
            id: string;
            locale: string;
            name: string;
            description: null | string;
            slug: string;
            children: components["schemas"]["CategoryTreeNode"][];
        };
        CreateCategoryRequest: {
            /** Format: uuid */
            parentId: null | string;
            /** Format: int32 */
            sortOrder: number | string;
            translations: components["schemas"]["CategoryTranslationDto"][];
        };
        CreateDigitalFileRequest: {
            name: string;
            /** Format: uuid */
            uploadId: string;
            /** Format: uuid */
            variantId?: null | string;
        };
        CreateProductRequest: {
            /** Format: uuid */
            productTypeId: string;
            /** Format: uuid */
            categoryId: string;
            translations: components["schemas"]["ProductTranslationDto"][];
            attributes: components["schemas"]["ProductAttributeDto"][];
        };
        CreateProductTypeRequest: {
            code: string;
            /** Format: int32 */
            sortOrder: number | string;
            names: components["schemas"]["LabelDto"][];
            attributes: components["schemas"]["AttributeDto"][];
        };
        CreateTaxonRequest: {
            /** Format: int32 */
            sortOrder: number | string;
            translations: components["schemas"]["TaxonTranslationDto"][];
        };
        DigitalFileView: {
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            productId: string;
            /** Format: uuid */
            variantId: null | string;
            name: string;
            /** Format: int64 */
            version: number | string;
            versions: components["schemas"]["FileVersionView"][];
            source: null | components["schemas"]["FileSourceDto"];
            license: null | components["schemas"]["SaleLicenseDto"];
        };
        FileSourceDto: {
            kind: string;
            owner: null | string;
            sourceUrl: null | string;
            license: null | string;
            /** Format: uuid */
            evidenceUploadId: null | string;
            /** Format: date */
            validUntil: null | string;
            scope: null | string;
            attribution: null | string;
            printForSale: boolean;
            distributeFile: boolean;
            grantBuyerPrintForSale: boolean;
            shareAlike: boolean;
        };
        FileUploadView: {
            /** Format: uuid */
            id: string;
            purpose: string;
            fileName: string;
            contentType: string;
            /** Format: int64 */
            size: number | string;
            status: string;
            rejectReason: null | string;
            sha256: null | string;
            /** Format: date-time */
            createdAt: string;
        };
        FileVersionView: {
            /** Format: int32 */
            number: number | string;
            /** Format: uuid */
            uploadId: string;
            sha256: string;
            /** Format: int64 */
            size: number | string;
            kind: string;
            fileName: string;
            createdBy: string;
            /** Format: date-time */
            createdAt: string;
        };
        FlagFacets: {
            /** Format: int32 */
            inStock: number | string;
            /** Format: int32 */
            needsPrint: number | string;
            /** Format: int32 */
            hasFile: number | string;
        };
        LabelDto: {
            locale: string;
            label: string;
        };
        LocaleSlug: {
            locale: string;
            slug: string;
        };
        LocaleSlugView: {
            locale: string;
            slug: string;
        };
        LocalizedTextDto: {
            locale: string;
            text: string;
        };
        MoveCategoryRequest: {
            /** Format: uuid */
            parentId: null | string;
            /** Format: int64 */
            version: number | string;
        };
        PriceDiff: {
            /** Format: uuid */
            variantId: string;
            sku: string;
            /** Format: int64 */
            current: null | number | string;
            /** Format: int64 */
            proposed: number | string;
        };
        ProductAdminDetail: {
            /** Format: uuid */
            id: string;
            /** Format: uuid */
            productTypeId: string;
            /** Format: uuid */
            categoryId: string;
            status: string;
            /** Format: int64 */
            version: number | string;
            translations: components["schemas"]["ProductTranslationDto"][];
            attributes: components["schemas"]["ProductAttributeDto"][];
            taxonIds: string[];
            variants: components["schemas"]["ProductVariantDto"][];
        };
        ProductAttributeDto: {
            code: string;
            values: string[];
        };
        ProductMediaDto: {
            /** Format: uuid */
            mediaId: string;
            /** Format: uuid */
            variantId: null | string;
            alt: components["schemas"]["LocalizedTextDto"][];
        };
        ProductMediaView: {
            /** Format: int64 */
            version: number | string;
            media: components["schemas"]["ProductMediaDto"][];
            previews: components["schemas"]["ProductPreviewView"][];
        };
        ProductPreviewDto: {
            sha256: string;
            /** Format: uuid */
            variantId: null | string;
        };
        ProductPreviewView: {
            bucket: string;
            key: string;
            sha256: string;
            /** Format: uuid */
            variantId: null | string;
        };
        ProductRevisionDiff: {
            /** Format: uuid */
            id: string;
            status: string;
            createdBy: string;
            rejectReason: null | string;
            /** Format: int64 */
            version: number | string;
            prices: components["schemas"]["PriceDiff"][];
            safety: null | components["schemas"]["SafetyDiff"];
        };
        ProductSafetyAdminView: {
            requiresSafetyInfo: boolean;
            warnings: components["schemas"]["LocalizedTextDto"][];
            usage: components["schemas"]["LocalizedTextDto"][];
            claims: components["schemas"]["SafetyClaimDto"][];
        };
        ProductSafetyView: {
            warning: null | string;
            usage: null | string;
            claims: components["schemas"]["SafetyClaimView"][];
        };
        ProductStatusChangeRow: {
            fromStatus: string;
            toStatus: string;
            actor: string;
            reason: null | string;
            /** Format: date-time */
            changedAt: string;
        };
        ProductTranslationDto: {
            locale: string;
            name: string;
            description: null | string;
            slug: string;
            seoTitle: null | string;
            seoDescription: null | string;
        };
        ProductTypeAdminRow: {
            /** Format: uuid */
            id: string;
            code: string;
            /** Format: int32 */
            sortOrder: number | string;
            archived: boolean;
            /** Format: int64 */
            version: number | string;
            names: components["schemas"]["LabelDto"][];
            attributes: components["schemas"]["ProductTypeAttributeRow"][];
            requiresSafetyInfo: boolean;
            warnings: components["schemas"]["LocalizedTextDto"][];
        };
        ProductTypeAttributeRow: {
            /** Format: uuid */
            id: string;
            code: string;
            dataType: string;
            unit: null | string;
            required: boolean;
            variant: boolean;
            labels: components["schemas"]["LabelDto"][];
            values: components["schemas"]["ProductTypeValueRow"][];
        };
        ProductTypeValueRow: {
            /** Format: uuid */
            id: string;
            code: string;
            labels: components["schemas"]["LabelDto"][];
        };
        ProductVariantDto: {
            /** Format: uuid */
            id: string;
            sku: string;
            options: components["schemas"]["VariantOptionDto"][];
            active: boolean;
            data: components["schemas"]["VariantDataDto"];
            /** Format: int64 */
            price?: null | number | string;
        };
        PublicMediaView: {
            /** Format: uuid */
            mediaId: string;
            /** Format: uuid */
            variantId: null | string;
            alt: null | string;
        };
        PublicProductView: {
            /** Format: uuid */
            id: string;
            locale: string;
            name: string;
            description: null | string;
            slug: string;
            seoTitle: null | string;
            seoDescription: null | string;
            /** Format: uuid */
            categoryId: string;
            taxonIds: string[];
            attributes: components["schemas"]["ProductAttributeDto"][];
            variants: components["schemas"]["PublicVariantView"][];
            media: components["schemas"]["PublicMediaView"][];
            alternates: components["schemas"]["LocaleSlugView"][];
        };
        PublicVariantView: {
            /** Format: uuid */
            id: string;
            sku: string;
            options: components["schemas"]["VariantOptionDto"][];
            /** Format: int64 */
            price: null | number | string;
        };
        RequestUploadRequest: {
            fileName: string;
            contentType: string;
            /** Format: int64 */
            size: number | string;
            purpose?: null | string;
        };
        ReviewItem: {
            /** Format: uuid */
            productId: string;
            /** Format: int64 */
            version: number | string;
        };
        ReviewItemResult: {
            /** Format: uuid */
            productId: string;
            succeeded: boolean;
            code: null | string;
            message: null | string;
            details: null | string[];
        };
        ReviewProductRequest: {
            action: string;
            reason: null | string;
            /** Format: int64 */
            version: number | string;
        };
        ReviewProductsRequest: {
            action: string;
            reason: null | string;
            items: components["schemas"]["ReviewItem"][];
        };
        SafetyClaimDto: {
            kind: string;
            /** Format: uuid */
            evidenceUploadId: string;
            statements: components["schemas"]["LocalizedTextDto"][];
        };
        SafetyClaimView: {
            kind: string;
            statement: string;
        };
        SafetyDiff: {
            currentUsage: components["schemas"]["LocalizedTextDto"][];
            proposedUsage: components["schemas"]["LocalizedTextDto"][];
            currentClaims: components["schemas"]["SafetyClaimDto"][];
            proposedClaims: components["schemas"]["SafetyClaimDto"][];
        };
        SaleLicenseDto: {
            kind: string;
            forbidRedistribution: boolean;
            includeAttribution: boolean;
        };
        SearchFacets: {
            categories: components["schemas"]["CategoryFacet"][];
            attributes: components["schemas"]["AttributeFacet"][];
            flags: components["schemas"]["FlagFacets"];
        };
        SearchHit: {
            /** Format: uuid */
            variantId: string;
            /** Format: uuid */
            productId: string;
            sku: string;
            name: string;
            match: string;
            /** Format: float */
            score: number | string;
            /** Format: int64 */
            price: null | number | string;
        };
        SetFileRightsRequest: {
            source: components["schemas"]["FileSourceDto"];
            /** Format: int64 */
            version: number | string;
            license?: null | components["schemas"]["SaleLicenseDto"];
        };
        SetProductMediaRequest: {
            media: components["schemas"]["ProductMediaDto"][];
            /** Format: int64 */
            version: number | string;
        };
        SetProductPreviewsRequest: {
            previews: components["schemas"]["ProductPreviewDto"][];
            /** Format: int64 */
            version: number | string;
        };
        SetProductSafetyRequest: {
            usage: components["schemas"]["LocalizedTextDto"][];
            claims: components["schemas"]["SafetyClaimDto"][];
            /** Format: int64 */
            version: number | string;
        };
        SetProductTaxaRequest: {
            ids: string[];
        };
        SetProductTypeSafetyRequest: {
            requiresSafetyInfo: boolean;
            warnings: components["schemas"]["LocalizedTextDto"][];
            /** Format: int64 */
            version: number | string;
        };
        SetVariantActiveRequest: {
            active: boolean;
            /** Format: int64 */
            version: number | string;
        };
        SetVariantCostRequest: {
            /** Format: int64 */
            material: number | string;
            /** Format: int64 */
            machine: number | string;
            /** Format: int64 */
            labor: number | string;
            /** Format: int64 */
            parts: number | string;
            /** Format: int64 */
            postProcessing: number | string;
            /** Format: int64 */
            waste: number | string;
            /** Format: int64 */
            packaging: number | string;
            /** Format: int64 */
            version: number | string;
        };
        SetVariantPriceRequest: {
            /** Format: int64 */
            price: number | string;
            /** Format: int64 */
            version: number | string;
        };
        SubmitProductRequest: {
            /** Format: int64 */
            version: number | string;
        };
        TaxonAdminRow: {
            /** Format: uuid */
            id: string;
            /** Format: int32 */
            sortOrder: number | string;
            archived: boolean;
            /** Format: int64 */
            version: number | string;
            translations: components["schemas"]["TaxonTranslationDto"][];
        };
        TaxonTranslationDto: {
            locale: string;
            name: string;
            description: null | string;
            slug: string;
        };
        TaxonView: {
            /** Format: uuid */
            id: string;
            locale: string;
            name: string;
            description: null | string;
            slug: string;
        };
        UpdateCategoryRequest: {
            /** Format: int32 */
            sortOrder: number | string;
            translations: components["schemas"]["CategoryTranslationDto"][];
            /** Format: int64 */
            version: number | string;
        };
        UpdateProductRequest: {
            /** Format: uuid */
            productTypeId: string;
            /** Format: uuid */
            categoryId: string;
            translations: components["schemas"]["ProductTranslationDto"][];
            attributes: components["schemas"]["ProductAttributeDto"][];
            /** Format: int64 */
            version: number | string;
        };
        UpdateProductTypeRequest: {
            /** Format: int32 */
            sortOrder: number | string;
            names: components["schemas"]["LabelDto"][];
            attributes: components["schemas"]["AttributeDto"][];
            /** Format: int64 */
            version: number | string;
        };
        UpdateTaxonRequest: {
            /** Format: int32 */
            sortOrder: number | string;
            translations: components["schemas"]["TaxonTranslationDto"][];
            /** Format: int64 */
            version: number | string;
        };
        UpdateVariantRequest: {
            data: components["schemas"]["VariantDataDto"];
            /** Format: int64 */
            version: number | string;
        };
        UploadTicket: {
            /** Format: uuid */
            id: string;
            /** Format: uri */
            url: string;
            contentType: string;
            /** Format: date-time */
            expiresAt: string;
        };
        VariantCostView: {
            /** Format: int64 */
            material: number | string;
            /** Format: int64 */
            machine: number | string;
            /** Format: int64 */
            labor: number | string;
            /** Format: int64 */
            parts: number | string;
            /** Format: int64 */
            postProcessing: number | string;
            /** Format: int64 */
            waste: number | string;
            /** Format: int64 */
            packaging: number | string;
            /** Format: int64 */
            total: number | string;
        };
        VariantDataDto: {
            trackingMode: string;
            /** Format: int32 */
            weightGrams: null | number | string;
            /** Format: int32 */
            lengthMm: null | number | string;
            /** Format: int32 */
            widthMm: null | number | string;
            /** Format: int32 */
            heightMm: null | number | string;
            images: string[];
            supplyMethod?: null | string;
        };
        VariantOptionDto: {
            code: string;
            value: string;
        };
        VariantPriceHistoryRow: {
            /** Format: int64 */
            price: number | string;
            changedBy: string;
            /** Format: date-time */
            changedAt: string;
        };
        VariantPriceView: {
            /** Format: uuid */
            variantId: string;
            /** Format: int64 */
            price: number | string;
        };
        VariantSupplyView: {
            supplyMethod: string;
            /** Format: int32 */
            available: number | string;
            /** Format: int32 */
            fromStock: number | string;
            /** Format: int32 */
            toMake: number | string;
            /** Format: int32 */
            unavailable: number | string;
            labels: string[];
        };
    };
    responses: never;
    parameters: never;
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export type operations = Record<string, never>;
