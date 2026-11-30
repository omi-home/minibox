# Minibox — quy ước cho người và agent

Nguồn sự thật: `docs/technical-spec.md` (kỹ thuật), `docs/business-requirements.md` (nghiệp vụ). Lệnh chuẩn: `node scripts/{test,accept,e2e,dev}.mjs` (spec §9.3).

## Comment tài liệu (spec §8.7)

- **Backend Go** (`src/backend/**/*.go`, gói không phải test): doc comment cho mọi identifier exported và `// Package …` cho mỗi gói; câu đầu bắt đầu bằng tên identifier, nêu điều kiện, lỗi trả về (mã `apperr`). `revive` trong CI chặn thiếu comment. Mã .NET còn lại (đến #610) giữ chuẩn XML documentation cũ.
- **Frontend** (`src/frontend`): TSDoc cho mọi export — câu tóm tắt, `@param name - mô tả`, `@returns`, `@throws`, `@remarks`/`@example`. `pnpm lint` chặn thiếu comment và sai cú pháp TSDoc.
- Viết tiếng Việt, nói ý nghĩa/hợp đồng chứ không lặp tên hay kiểu. Không bắt buộc với test và file cấu hình.

## Kiến trúc backend Go (spec §1.1, §4.5, §5.1–§5.4, CR #595)

- Một module `src/backend/go.mod`. Khung chuẩn = template `src/backend/templates/service` (`go run ./tools/newservice -n <svc>`): `services/<svc>/{cmd, contracts, internal/{domain, app, store, api}}`.
- `cmd/<svc>/main.go` chỉ ghép + chạy. `internal/api` mỏng (cài interface sinh từ `contracts/openapi/<svc>.yaml`), không import `store`. Handler nghiệp vụ ở `internal/app/{command,query}`; port ở `internal/app/ports.go`; `internal/store` chỉ cài port bằng pgx + sqlc.
- Command: aggregate + repository + `uow.Do` (dữ liệu + outbox + audit một transaction, không commit tay); query: read sqlc chiếu thẳng ra DTO. Không mediator, không ORM.
- Chỉ query có tham số; cấm ghép chuỗi vào SQL (`gosec` chặn).
- Next.js chỉ gọi BFF (`bff-shop`, `bff-admin`); BFF giữ phiên, không chứa nghiệp vụ. Gateway chỉ nhận webhook bên thứ ba.
- `internal/` của Go + `tools/archtest` chặn vi phạm luật import.
- Port .NET → Go không dịch 1-1: viết đúng idiom Go và chiều phụ thuộc Clean Architecture ngay lần đầu. `pkg` chia nhóm thuần (`apperr`, `money`, `quantity`, `currentuser`, `authz`) và hạ tầng (spec §5.3); kiểu thư viện ngoài (pgx, JWT, HTTP) không lộ ra `domain`/`app`; `app` dùng `uow.Do(ctx, func(ctx) error)`, người gọi đọc bằng `currentuser.From`.
- Đặt tên đầy đủ, không viết tắt (biến, tham số, receiver, cả trong test); chỉ giữ `ctx`, `err`, `tx`, `w`/`r` (HTTP handler), `t`/`m` (test), `i`, `ok`, `id`.
- Đang chuyển (CR #595): mã .NET còn lại chỉ sửa lỗi, không thêm tính năng cho service đã có task port; gỡ ở #610.

## Component React

- Mọi component (kể cả page/layout/route của Next.js) viết dạng **arrow function**: `export const Button = (props: ButtonProps) => …`;
  default export thì `const Page = () => …; export default Page;`; component generic dùng `<T,>(…) => …`. Hook và hàm tiện ích không bắt buộc.
- `pnpm lint` chặn (`react/function-component-definition` + cấm `export default function`), cấu hình ở `src/frontend/packages/config/eslint.config.mjs`.

## Giao diện

- Trước khi làm UI đọc `docs/design-system.md` (token, component nào dùng khi nào, hình khối, chuyển động, giọng văn, checklist); xem thật ở route `/design`.
