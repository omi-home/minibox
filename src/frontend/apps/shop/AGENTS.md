<!-- BEGIN:nextjs-agent-rules -->

## This is NOT the Next.js you know

This version has breaking changes — APIs, conventions, and file structure may all differ from your training data. Read the relevant guide in `node_modules/next/dist/docs/` (resolved from this file's directory; in monorepos the `next` package may not be visible from the repo root) before writing any code. Heed deprecation notices.

This block is written and re-added by `next dev` — verify at `node_modules/next/dist/server/lib/generate-agent-files.js`. Removing it from a diff only re-creates the uncommitted change; committing it with your work keeps the tree clean.

<!-- END:nextjs-agent-rules -->

## Đặt code ở đâu

Mọi mã nằm trong `src/`, import chéo thư mục bằng alias `@/*` (→ `src/*`); unit test để cạnh file (`*.test.ts[x]`), e2e ở `src/frontend/e2e`.

| Thư mục | Chứa |
|---|---|
| `src/app/` | Route App Router mỏng: `page`/`layout`/`route` chỉ đọc tham số rồi gọi feature. Nhóm route: `(auth)` trang xác thực, `(dashboard)` khung admin / `(vi)` root layout tiếng Việt của shop, `[locale]` bản ngôn ngữ khác. API `/api/*` do bff-shop (Go) phục vụ, không có Route Handler. |
| `src/features/<tên>/` | Nghiệp vụ theo phân hệ: `components/` (UI riêng feature), `services/` (gọi API, logic thuần), `actions/` (server action). Chỉ tạo thư mục con khi có code. |
| `src/components/layout/` | Khung dùng chung trong app (shell, header, menu). Primitive UI dùng `@minibox/ui`, không tạo `components/ui`. |
| `src/lib/` | Hạ tầng không thuộc nghiệp vụ: client bff-shop (`bff.ts`, phiên/chuỗi giao diện), i18n, SEO, thông báo. |
| `src/config/` | Hằng/cấu hình tĩnh của app (vd. menu, tên cookie). |
| `src/proxy.ts`, `src/instrumentation.ts` | Proxy (làm mới phiên qua bff-shop, chuyển `/api/*` khi không có Caddy) và OpenTelemetry. |

Phụ thuộc một chiều: `app` → `features` → `components`/`lib`/`config`; `lib` không import `features`/`components`.
