# Minibox — Đặc tả kỹ thuật

Phiên bản: 1.0 — Ngày lập: 25/11/2026 — Nguồn yêu cầu: [business-requirements.md](business-requirements.md) (BRD v1.0).

Tài liệu này chốt các quyết định kỹ thuật để triển khai BRD. Mọi mã `BR-*`, `CFG-*`, `OPEN-*` tham chiếu BRD. Thông số `CFG` vẫn là đề xuất chờ PO (OPEN-01); điểm `OPEN` ảnh hưởng tiền/pháp lý/quyền được giữ trạng thái chờ, không đoán.

## 0. Tóm tắt quyết định

| # | Chủ đề | Quyết định |
|---|---|---|
| D1 | Stack | Backend Go (bản ổn định mới nhất lúc khởi tạo, ghim trong `go.mod`), frontend Next.js (bản ổn định mới nhất lúc khởi tạo, ghim lockfile), PostgreSQL 18, monorepo (CR #595) |
| D2 | Ranh giới | 12 microservice theo miền BRD (thêm `localization`, CR #387), mỗi service một schema + role DB riêng |
| D3 | Giao tiếp | REST đồng bộ cho truy vấn; lệnh/sự kiện qua RabbitMQ với transactional outbox/inbox tự viết trong `pkg/` (CR #595); saga đặt hàng do `order` điều phối |
| D4 | Xác thực | Identity tự xây (không dùng IdP/thư viện identity có sẵn), tự cấp JWT + refresh token; MFA TOTP bắt buộc cho nhân viên |
| D5 | Phân quyền | Quyền + phạm vi farm/kho nằm trong access token 5 phút; thư viện kiểm tra dùng chung |
| D6 | Frontend, BFF, gateway | 2 app Next.js App Router (`shop`, `admin`) chỉ làm UI/SSR; mỗi app một BFF Go (`bff-shop`, `bff-admin`) giữ phiên và gộp dữ liệu; client TS sinh từ OpenAPI của BFF; một `gateway` Go chỉ nhận chiều vào từ bên thứ ba, dựng khi có webhook bên ngoài đầu tiên (CR #595, §1.1) |
| D7 | File | SeaweedFS (API S3) tự host, bucket và credential theo service, presigned URL |
| D8 | Tìm kiếm | PostgreSQL `unaccent` + `pg_trgm` trong schema `catalog` |
| D9 | Database as code | Bootstrap SQL idempotent + `src/backend/services/<svc>/database/` tổ chức kiểu SQL Server Database Project (SQL trạng thái đích theo loại đối tượng + script migration có phiên bản, CR #427); migrator Go trong `pkg/migrate`; truy cập dữ liệu bằng pgx v5 + sqlc, chỉ query có tham số (CR #595) |
| D10 | Kiến trúc mã | Clean Architecture theo cách viết Go: `services/<svc>/{cmd, contracts, internal/{domain, app, store, api}}`, CQRS (command qua aggregate + repository + `uow.Do`, query chiếu thẳng ra DTO), không mediator; luật phụ thuộc kiểm bằng `internal/` của Go + archtest (CR #595) |
| D11 | Repo | Root sạch (không `package.json`/`node_modules`): code ở `src/frontend/`, `src/backend/`; `database/`, `contracts/`, `deploy/`, `scripts/` cùng cấp `src/` (CR #348) |
| D12 | Môi trường | dev trên máy dev; staging + production trên homeserver Ubuntu bằng Docker Compose |
| D13 | Deploy | Image trên GHCR; GitHub Actions vào tailnet (Tailscale) và SSH chạy script deploy; production qua Environment có owner duyệt |
| D14 | Secret | File trên server ngoài repo, mount dạng Docker secret |
| D15 | Observability | OpenTelemetry → Grafana LGTM (Loki, Tempo, Prometheus, Grafana) |
| D16 | Backup | pgBackRest + WAL liên tục (PITR); restic cho file và secret; restore thử tự động hằng tuần |
| D17 | Test | `go test` + testcontainers-go + archtest, oasdiff, Vitest, Playwright; lệnh chuẩn `node scripts/*.mjs` ở root (CR #595) |
| D18 | "Hợp đồng mẫu" M0 | Hợp đồng API/sự kiện mẫu (OpenAPI của `identity` + sự kiện `identity.AccountRegistered.v1`), không phải văn bản pháp lý |
| D19 | Đa ngôn ngữ | Locale cấu hình trong DB (service `localization`), chuỗi UI từ API, nội dung dịch bằng `*_translation` ở service sở hữu; vi ở gốc `/`, locale khác `/<locale>/`; tiền tệ chỉ hiển thị, giao dịch VND (CR #387, §6.6) |

**Chuyển .NET → Go (CR #595), đã xong.** Tài liệu này mô tả hệ thống bằng Go. Việc chuyển đã đi theo kiểu strangler: nền Go (`pkg/`, migrator, outbox, template) → `localization` (pilot) → `identity` → `bff-admin`, `bff-shop` → `catalog` (#608 → #624) → `content` (#609 → #625); mã .NET, building blocks và template dotnet đã gỡ hẳn ở #610. Hợp đồng (`contracts/`) và schema (`database/`) giữ nguyên qua lần chuyển; migration lịch sử còn nhắc bảng Wolverine và journal DbUp (`pkg/migrate` đọc tiếp journal đó).

## 1. Kiến trúc tổng thể và ranh giới service

12 service Go sau Caddy (TLS), hai BFF Go và hai app Next.js chỉ làm UI. Chỉ Caddy mở ra ngoài; service, BFF và gateway chỉ nằm trong mạng nội bộ của môi trường.

### 1.1 Topology

```
Internet ──► Caddy (TLS, định tuyến theo host)
  shop.<domain>    /api/* ─► bff-shop  (Go)    /* ─► frontend-shop  (Next.js: UI + SSR)
  admin.<domain>   /api/* ─► bff-admin (Go)    /* ─► frontend-admin (Next.js: UI)
  hooks.<domain>          ─► gateway   (Go)   ◄── ngân hàng, hãng giao, hóa đơn điện tử, đối tác
──────────────── mạng nội bộ ────────────────
bff-* ──REST + token người dùng──► service      gateway ──lệnh qua RabbitMQ──► service sở hữu
service ↔ RabbitMQ (outbox/inbox) ; service ──► schema PostgreSQL của mình
```

- **Next.js** chỉ render UI. Server Component/Action gọi BFF qua mạng nội bộ, chuyển tiếp cookie phiên. Trình duyệt gọi `/api/*` cùng origin. Next không giữ token, không gọi thẳng service.
- **BFF** (`bff-shop`, `bff-admin`, mỗi app một BFF, không dùng chung) thiết kế API theo màn hình, không proxy y nguyên service. BFF giữ phiên (§3.2), chạy OAuth PKCE (§3.3), luồng step-up MFA (§3.5), gộp dữ liệu nhiều service (dashboard admin), ánh xạ `type` RFC 9457 sang thông báo theo locale (§6.5), sinh/chuyển tiếp `Idempotency-Key`, kiểm `Origin` chống CSRF (§6.6). BFF không chứa nghiệp vụ và không có schema DB, trừ bảng phiên nếu cần.
- **Gateway** chỉ nhận chiều vào từ bên thứ ba (§7.3). Gọi ra ngoài vẫn do adapter của service sở hữu đảm nhận.

| Service | Sở hữu (nguồn sự thật) | Xuất hiện từ |
|---|---|---|
| `identity` | Tài khoản khách/nhân viên, mật khẩu, MFA, liên kết Google/Facebook, token, vai trò/quyền/phạm vi farm-kho, claim đơn guest | M0 |
| `catalog` | Danh mục, thuộc tính, sản phẩm/biến thể/SKU, giá niêm yết, xuất bản, file số + hồ sơ quyền + giấy phép + quyền tải, tìm kiếm, wishlist/báo có hàng | M1 |
| `content` | CMS, media công khai, đánh giá, hỏi đáp/bình luận | M1 (media), M6 đầy đủ |
| `order` | Giỏ, báo giá, khuyến mãi, đơn/dòng đơn, snapshot, saga đặt hàng, trả hàng/bảo hành theo dòng | M1 (giỏ), M2 |
| `payment` | Kế hoạch thanh toán, nghĩa vụ (file/cọc/dư/phí giao), tiền vào và phân bổ, VietQR, COD, hoàn tiền thủ công, đối soát | M2 |
| `minixu` | Sổ xu theo lô, giữ/tiêu/hoàn/thu hồi, hạn, claim xu guest | M2 (giữ/tiêu), M4 đầy đủ |
| `inventory` | Kho/khu/bin, tồn theo trạng thái, lô/serial/cuộn, giữ tồn, điều chuyển, kiểm kê, cách ly/loại B, đóng kiện, vận đơn GHN/GHTK/SPX | M2 (giữ tồn), M3 |
| `farm` | Farm, máy, vật liệu, BOM/routing có phiên bản, yêu cầu in, mẻ, QC, lỗi/in lại, bảo trì, giá thành sản xuất | M3 |
| `purchasing` | Nhà cung cấp, đề nghị/đơn mua, nhận hàng, trả NCC, công nợ, đề xuất bổ sung tồn | M5 (nhận hàng cơ bản ở M3) |
| `finance` | Chủ thể pháp lý theo thời gian, hóa đơn điện tử, thu/chi/điều chỉnh, kỳ đối soát, báo cáo lợi nhuận/tiền (read model từ sự kiện) | M4 |
| `support` | Ticket, ghi chú nội bộ, thông báo email/in-app (gộp, chống gửi lặp) | M4 |
| `localization` | Danh mục locale (bật/tắt, thứ tự, fallback), chuỗi giao diện theo key/namespace/locale (nháp → xuất bản, audit), tiền tệ hiển thị, tỷ giá; phát `localization.LocaleChanged` | M0 |

Quy tắc ranh giới:

- Không service nào đọc schema của service khác. Dữ liệu chéo lấy qua REST hoặc read model dựng từ sự kiện.
- Mỗi service giữ phần CFG của mình (bảng tham số có lịch hiệu lực) và audit append-only trong schema của mình, qua building blocks dùng chung.
- Dashboard admin do BFF `admin` ghép từ API từng service; báo cáo liên miền (lợi nhuận, tiền) do `finance` dựng từ sự kiện.
- Building blocks chỉ chứa hạ tầng (quyền, outbox/inbox, audit, kiểu tiền, OpenTelemetry), không chứa nghiệp vụ.

## 2. Giao tiếp và tính nhất quán

### 2.1 Kênh

- **REST đồng bộ** chỉ cho truy vấn (ví dụ `order` hỏi `catalog` giá/biến thể khi báo giá). Có timeout; chỉ retry GET. Không dùng REST để đổi trạng thái service khác.
- **Lệnh/sự kiện qua RabbitMQ** bằng outbox/inbox tự viết trong `pkg/outbox`, `pkg/inbox` (CR #595). Bảng `outbox`/`inbox` nằm trong schema của service, tạo bằng migration, ghi cùng transaction pgx với dữ liệu nghiệp vụ (`uow.Do`). Relay đọc `outbox` bằng `SELECT … FOR UPDATE SKIP LOCKED` theo lô, publish bằng `amqp091-go` có publisher confirm, đánh dấu đã gửi sau khi broker xác nhận (at-least-once). Header message mang `message_id`, `traceparent`. Role runtime không có DDL.
- Phía nhận khử trùng theo message id; mọi handler idempotent. Retry có backoff; quá số lần → dead-letter queue + cảnh báo + công cụ replay cho vai trò Kỹ thuật.
- **Hợp đồng sự kiện**: JSON Schema có phiên bản trong `contracts/events/`; thay đổi phá vỡ phải tạo phiên bản mới (CI kiểm).
- **Lịch sử (.NET, thay bởi CR #595):** bản .NET dùng Wolverine + EF Core outbox (spike #188/#429). Bảng `wolverine_*` đã được thay bằng `outbox`/`inbox` (mẫu `src/backend/templates/service/database/scripts/migrations/0003_outbox-inbox.sql`) trong migration của từng service lúc port; migration đó tự chặn nếu còn envelope chưa gửi/chưa xử lý hoặc dead letter.

### 2.2 Saga đặt hàng (`order` điều phối, trạng thái saga lưu trong schema `order`)

1. Tạo đơn `pending_confirmation` kèm snapshot (giá, ưu đãi, chính sách, pháp lý) và kế hoạch thanh toán dự kiến.
2. Gửi lần lượt `inventory.ReserveStock` → `minixu.ReserveXu` → `payment.OpenPaymentPlan`; mỗi bước trả `Reserved` hoặc `Rejected`.
3. Đủ cả ba → chuyển trạng thái kế tiếp theo phương thức (chờ chuyển khoản, xác nhận COD, chờ duyệt phần in).
4. Bước nào bị từ chối hoặc quá timeout → lệnh bù trừ (`ReleaseStock`, `ReleaseXu`), đơn về `awaiting_customer` hoặc `cancelled` kèm lý do.

Khách không thấy "đã xác nhận" trước bước 3 (BRD §6.1 bước 3); BFF hiển thị "đang xử lý" và poll trạng thái.

### 2.3 Hạn giữ và tiền đến muộn

- Service sở hữu nguồn lực tự quản hạn: `inventory` tự giải phóng giữ tồn theo CFG-11/12/13 và phát sự kiện, không phụ thuộc `order`.
- Tiền đến sau khi hết hạn: `payment` ghi vào tài khoản chờ xử lý + hàng đợi đối soát, không tự khởi động lại đơn (BRD §6.5).

### 2.4 Chống trùng và tranh chấp

- Mọi API ghi từ BFF bắt buộc header `Idempotency-Key`; service lưu khóa + kết quả, nên bấm lặp/retry không tạo bản ghi trùng (BRD §5.2).
- Giữ tồn, trừ ngân sách khuyến mãi, giữ xu theo lô dùng cập nhật có điều kiện (`UPDATE … WHERE available >= @qty`) cùng ràng buộc `CHECK (available >= 0)`: không bán âm, không vượt ngân sách khi đặt đồng thời.

### 2.5 Tiền, sổ và thời gian

- Tiền VND lưu `bigint` theo đồng, không dùng số thực. Phân bổ ưu đãi/xu/phần dư theo phần dư lớn nhất với thứ tự xác định, lưu kết quả trên từng dòng (BRD §6.4).
- Sổ tiền (`payment`) và sổ xu (`minixu`) chỉ ghi thêm; sửa bằng bút toán điều chỉnh. Bất biến có test: tổng phân bổ = tổng tiền vào; số dư xu = tổng sổ.
- Thời gian lưu UTC (`timestamptz`). Hiển thị theo múi giờ người xem (§6.6); mốc nghiệp vụ (kỳ đối soát/báo cáo, hạn xu, hạn giữ) tính theo múi giờ cửa hàng (CFG, mặc định `Asia/Ho_Chi_Minh`).

## 3. Identity và phân quyền

### 3.1 Tài khoản và mật khẩu

- Một bảng tài khoản cho khách và nhân viên, phân biệt `kind` (`customer` | `staff`). Định danh đăng nhập: email hoặc username.
- Số điện thoại chỉ là thông tin liên hệ; đăng nhập bằng số điện thoại tắt bằng cờ đến khi OPEN-07 được quyết định.
- Mật khẩu băm Argon2id, tham số tối thiểu theo OWASP (19 MiB, t=2, p=1); băm lại khi đăng nhập nếu đổi tham số. Tối thiểu 10 ký tự, chặn danh sách mật khẩu phổ biến (offline).
- Không tiết lộ tài khoản tồn tại (thông báo lỗi chung). Giới hạn tốc độ theo tài khoản và IP, khóa tạm tăng dần.
- Dữ liệu của chính khách (#517): `GET|PUT /me/profile` (họ tên, số điện thoại liên hệ chuẩn hoá trên `account`), sổ địa chỉ `GET|POST /me/addresses`, `PUT|DELETE /me/addresses/{id}` (bảng `address`, hai cấp tỉnh/thành + phường/xã, tối đa 20, một mặc định; địa chỉ không có hoặc của người khác trả 404). Đổi mật khẩu `POST /auth/password/change` cần mật khẩu hiện tại (sai đếm theo tài khoản, khoá tạm như đăng nhập), thu hồi mọi phiên khác và giữ phiên của refresh token BFF gửi kèm.

### 3.2 Token (tự viết)

- **Access token**: JWT ES256, 5 phút. Claim: `sub`, `kind`, `perms`, `auth_time`, `amr`, `jti`. Khóa ký xoay vòng; JWKS công bố trong mạng nội bộ, service cache JWKS để tự kiểm tra.
- **Refresh token**: ngẫu nhiên 256 bit, lưu bản băm, xoay vòng mỗi lần dùng; phát hiện dùng lại token cũ → thu hồi cả chuỗi. Khách: 30 ngày trượt. Nhân viên: tối đa 8 giờ, hết hạn khi không hoạt động 30 phút.
- **BFF**: token chỉ ở phía server. Trình duyệt giữ cookie phiên mã hóa `httpOnly; Secure; SameSite=Lax`. `shop` và `admin` dùng domain và cookie riêng.
- **Service ↔ service**: REST nội bộ dùng token `kind=service` cấp theo client credentials cho từng service. RabbitMQ: mỗi môi trường một vhost, mỗi service một user chỉ có quyền trên queue của mình.

### 3.3 Đăng nhập xã hội và liên kết danh tính

BFF chạy OAuth2 authorization code + PKCE với Google/Facebook rồi chuyển code cho `identity` xác minh. Trùng email với tài khoản có sẵn **không tự gộp**: người dùng phải đăng nhập tài khoản cũ hoặc nhập mã xác minh gửi qua email mới liên kết được (BRD §5.3).

### 3.4 Xác minh email và claim đơn guest

- Mã/link xác minh email hết hạn sau 10 phút (CFG-21).
- Claim đơn guest cần email đã xác minh **và** token ngẫu nhiên trong link gửi tới email đặt hàng; mã đơn không đủ.
- Claim thành công → `identity` phát sự kiện để `order`, `catalog` (quyền tải) và `minixu` (xu chờ, trong hạn CFG-07) gắn dữ liệu vào tài khoản. Một đơn chỉ claim một lần (BR-XU-10).

### 3.5 MFA và xác thực lại

- TOTP (RFC 6238); secret mã hóa AES-GCM khi lưu; 10 mã khôi phục lưu bản băm.
- Nhân viên bắt buộc MFA: tài khoản staff chưa có MFA chỉ vào được màn hình đăng ký MFA. Khách tự chọn bật.
- Endpoint nhạy cảm (đổi quyền, hoàn tiền, điều chỉnh kho, cấu hình tài chính, xuất dữ liệu nhạy cảm, đổi tài khoản nhận hoàn) đòi `auth_time` ≤ 5 phút (cấu hình được) và `amr` có `mfa`; không đạt → `401 step_up_required`, BFF bật màn hình xác thực lại.

### 3.6 Phân quyền

- **Mã quyền**: `miền.tài-nguyên.hành-động` (ví dụ `inventory.adjustment.approve`, `customer.pii.read`).
- **Vai trò**: tập mã quyền; seed 11 vai trò BRD §3 làm mẫu, sửa được.
- **Phân công**: người + vai trò + phạm vi (`all` hoặc danh sách farm/kho); một người có nhiều phân công.
- Token mang `perms` gom theo phạm vi, ví dụ `{"*":[…], "wh:2":[…], "farm:1":[…]}`.
- Kiểm tra hai tầng: khai báo quyền trên route (middleware, hành động) và `authz.Ensure(perm, scope)` trong handler sau khi tải bản ghi (phạm vi dữ liệu). Gọi API trực tiếp thiếu quyền → 403, không phụ thuộc menu.
- Đổi quyền → thu hồi refresh token của người đó; hiệu lực trong ≤ 5 phút. Thay đổi quyền, đăng nhập, thay đổi MFA ghi audit append-only.
- Phân tách nhiệm vụ (người tạo ≠ người duyệt) và ngưỡng duyệt (CFG-23) do service nghiệp vụ áp dụng qua building blocks, bật/tắt theo loại nghiệp vụ (BRD §3).

## 4. Dữ liệu và database as code

### 4.1 Bố trí

- Mỗi môi trường một instance PostgreSQL 18, một database `minibox`, 12 schema (một schema mỗi service).
- Extension `unaccent`, `pg_trgm` trong schema `extensions`; chỉ cấp `USAGE` cho service cần.

### 4.2 Role

- Mỗi service hai role: `<svc>_migrator` (chủ schema, có DDL, chỉ dùng lúc deploy) và `<svc>_app` (runtime, chỉ DML trên schema của mình, không DDL, không chạm schema khác).
- Thu hồi quyền `PUBLIC` trên database và schema. Không ứng dụng nào dùng superuser. Role `db_admin` chỉ dùng cho bootstrap.

### 4.3 Bootstrap

`database/bootstrap/*.sql` idempotent (khối `DO`, `IF NOT EXISTS`), chạy bằng `db_admin`: tạo schema, role, extension, grant và `ALTER DEFAULT PRIVILEGES` để bảng mới của migrator tự cấp DML cho role app. Mật khẩu role chưa có được sinh ngẫu nhiên và ghi vào thư mục secret của môi trường. Lệnh: `node database/bootstrap/run.mjs <env> [--secrets <dir>]` (đẩy SQL vào psql của container `database-postgres`; file secret `<role>.password`, dev ở `deploy/dev/secrets/` đã .gitignore). Chỉ `catalog` được `USAGE` trên `extensions`. Bootstrap không `GRANT ... ON ALL TABLES` để không trả lại quyền mà migration đã thu hồi.

### 4.4 Cấu trúc `services/<svc>/database/` và migration

Mỗi service (= một schema) có thư mục `src/backend/services/<svc>/database/` (cùng module Go của backend, CR #632), tổ chức theo kiểu SQL Server Database Project (SSDT). Không dùng `.sqlproj`/dacpac vì chúng chỉ chạy với SQL Server (CR #427). Tên thư mục trong repo viết thường-kebab (kể cả `stored-procedures/`, `pre-deployment/`); ý nghĩa giữ như SSDT.

```
src/backend/services/<svc>/database/
├─ embed.go                       # package database: //go:embed scripts → biến Scripts
├─ tables/<bang>.sql              # CREATE TABLE trạng thái đích, kèm constraint, index, COMMENT
├─ views/<view>.sql
├─ functions/<ham>.sql            # function, trigger function
├─ stored-procedures/<thu_tuc>.sql
├─ security/<doi_tuong>.sql       # GRANT/REVOKE riêng của service (vd. REVOKE UPDATE, DELETE bảng append-only)
└─ scripts/
   ├─ pre-deployment/NNNN_mo-ta.sql   # chạy mọi lần deploy, trước Migrations; bắt buộc idempotent
   ├─ migrations/NNNN_mo-ta.sql       # chạy một lần theo journal; nguồn thay đổi thật của DB
   └─ post-deployment/NNNN_mo-ta.sql  # chạy mọi lần deploy, sau Migrations; bắt buộc idempotent
```

- Thư mục đối tượng (`tables/`, `views/`, `functions/`, `stored-procedures/`, `security/`) là **trạng thái đích**: một đối tượng một file, tên file = tên đối tượng, viết bằng `CREATE`. Chúng không được chạy khi deploy; dùng để đọc và review schema hiện tại. Mọi PR đổi schema phải sửa cả file trạng thái đích lẫn thêm script `migrations/`. Test `database/tests/state.test.mjs` chạy `scripts/` vào schema trống, `pg_dump --schema-only` (DDL + quyền), rồi dựng lại schema chỉ từ file trạng thái đích (functions → tables → views → stored-procedures → security) và so hai bản; lệch là fail, thông báo nêu dòng lệch. Dữ liệu tham chiếu (INSERT trong migration) không thuộc trạng thái đích. Thứ tự cột trong `CREATE TABLE` phải trùng thứ tự sau migration (cột `ADD COLUMN` nằm cuối).
- Script `scripts/` được nhúng vào binary của service (`embed.FS`, đường dẫn tương đối giữ nguyên `scripts/migrations/<file>.sql`…). Binary có chế độ `--migrate` chạy bằng role migrator; thứ tự Pre-Deployment → Migrations → Post-Deployment, trong mỗi nhóm theo tên. Journal `<svc>.schema_versions` (bảng journal do DbUp tạo trước đây, dùng tiếp nguyên dạng để không chạy lại script cũ: `schemaversionsid serial` khoá chính `PK_schema_versions_Id`, `scriptname varchar(255)` = đường dẫn `scripts/migrations/<file>.sql`, `applied timestamp` không múi giờ, giờ UTC) chỉ ghi script `migrations/`; chạy lại không đổi gì. Runner: `pkg/migrate`; `main.go` gọi `migrate.RunIfRequested(args, "<svc>", scripts)` trước khi khởi động server (mỗi script một transaction; lỗi → exit 1) (CR #595). `embed.go` (gói `minibox/services/<svc>/database`, `//go:embed scripts`, biến `Scripts`) do `tools/newservice` sinh; chỉ `cmd/<svc>` của chính service import gói này (archtest chặn service khác). Chuyển thư mục từ `database/schemas/<svc>/` (#632) không đổi `scriptname` trong journal nên migration đã áp không chạy lại.
- Schema chỉ do migrator tạo. Không tự sinh DDL lúc chạy (kể cả bảng outbox/inbox).
- Chỉ đi tiến, không có script down. Quay lui bằng migration mới; PITR là phương án cuối.
- Thay đổi phá vỡ theo expand → migrate → contract để bản cũ vẫn chạy trong lúc deploy.

### 4.5 Truy cập dữ liệu và quy ước

- **pgx v5 + sqlc** (CR #595): query viết bằng SQL trong `internal/store/queries/*.sql`, sqlc sinh code Go có kiểu vào `internal/store/db/` (không sửa tay). Cấu hình sqlc đọc schema từ `../../database/tables/` (tức `services/<svc>/database/tables/`) nên query lệch DDL là lỗi sinh code; integration test chạy trên DB đã migrate để bắt lệch còn lại.
- Chỉ dùng query có tham số (`$1`, `sqlc.arg`). Cấm ghép chuỗi vào SQL (`fmt.Sprintf`, `+`); tên định danh động (hiếm) phải qua allowlist và `pgx.Identifier.Sanitize`. CI chặn bằng lint (`gosec` G201/G202).
- Cập nhật có điều kiện và hàng loạt viết thẳng SQL: `UPDATE … WHERE available >= $1 RETURNING …` cho §2.4; `FOR UPDATE`, `pg_advisory_xact_lock`, `ON CONFLICT` dùng trực tiếp trong query sqlc.
- Tìm kiếm (§7.2) dùng `unaccent`, `similarity`, `ILIKE` trong query sqlc.
- Không ORM, không query builder, không lộ `pgx.Tx`/`pgxpool` ra `internal/app` (app chỉ thấy port).
- Tên `snake_case`; khóa chính UUIDv7 (`uuid.NewV7()` của `github.com/google/uuid`); mã cho người đọc (SKU, số đơn, số phiếu) là cột riêng có unique, không dùng làm bằng chứng quyền truy cập.
- Tiền `bigint` (đồng); thời gian `timestamptz`; bảng sửa được có cột `version` (optimistic concurrency).
- Không xóa mềm chung; đối tượng nghiệp vụ kết thúc bằng trạng thái (`archived`, `cancelled`…).
- **Bảng chỉ ghi thêm** (audit, sổ tiền, sổ xu, lịch sử trạng thái, kết quả QC): `REVOKE UPDATE, DELETE` khỏi role app trong migration. Mẫu: `src/backend/templates/service/database/patterns/append-only-table.sql` (cùng `locale-replica.sql`, `translation-table.sql`; mẫu chép tay, `newservice` không chép).
- **Lịch sử trạng thái**: mỗi đối tượng có trạng thái có bảng lịch sử ghi người/hệ thống, thời điểm, lý do, phiên bản (BRD §6.3).
- **CFG có lịch hiệu lực**: bảng `cfg_parameter(key, value jsonb, effective_from, approved_by)` mỗi service; giao dịch lưu snapshot giá trị đã áp dụng, không hồi tố (BRD §14).

### 4.6 Seed

Dữ liệu tham chiếu (vai trò mẫu, mã quyền) đi bằng migration. Dữ liệu demo ở `database/seed/demo/`, chỉ chạy khi `ENVIRONMENT` là `dev` hoặc `staging`; production từ chối (BRD §18). Lệnh: `ENVIRONMENT=<env> node database/seed/run.mjs [env]` — nạp `database/seed/demo/*.sql` theo tên trong một transaction; `ENVIRONMENT` thiếu/lạ hoặc khác tham số cũng bị từ chối.

## 5. Kiến trúc mã (Clean Architecture theo cách viết Go, CR #595)

### 5.1 Một service = một thư mục, phụ thuộc hướng vào trong

```
src/backend/services/<svc>/
  cmd/<svc>/main.go        # composition root: đọc cấu hình, --migrate, dựng pool/broker, ghép port → app → api, chạy server + relay outbox
  contracts/               # integration event/message công khai (struct + tên/phiên bản), không import gói nào của repo
  internal/domain/         # aggregate, entity, value object, domain event, máy trạng thái, lỗi có mã; chỉ import pkg/{money,apperr,...} thuần
  internal/app/            # command/<lệnh>.go, query/<truy vấn>.go, ports.go (interface repository/read/adapter); import domain + pkg
  internal/store/          # cài port: queries/*.sql + db/ (sqlc sinh), repository, read query; adapter ngoài ở internal/integrations/<provider>/ (kèm fake)
  internal/api/            # handler HTTP mỏng cài interface sinh từ OpenAPI (gen/), ánh xạ lỗi → RFC 9457; import app (+ contracts)
  internal/consumer/       # handler message RabbitMQ (khi có), mỏng như api
```

| Gói | Được import |
|---|---|
| `internal/domain` | `pkg` thuần (không I/O), stdlib |
| `internal/app` | `domain`, `pkg` thuần, `uow`/`audit` (chỉ `Do`/`Write`), `github.com/google/uuid`, `contracts` của chính service và của service khác |
| `internal/store`, `internal/integrations` | `app`, `domain`, `pkg`, pgx/sqlc, SDK provider |
| `internal/api`, `internal/consumer` | `app`, `pkg`, code sinh; **không** `store`, **không** gọi thẳng `domain` để đổi trạng thái |
| `cmd/<svc>` | mọi gói của service (composition root); chỉ đăng ký + ghép, không có handler/logic |
| `contracts` | stdlib |
| `bff/<app>/internal/*`, `gateway/internal/*` | như `api`/`integrations` của service; thêm client Go sinh từ `contracts/openapi/<svc>.yaml` (`internal/clients/<svc>`) và `services/<svc>/contracts`; không import `services/<svc>/internal` |

- Service khác chỉ được import `services/<svc>/contracts`; mọi gói khác nằm dưới `internal/` nên trình biên dịch Go tự chặn import chéo service.
- `tools/archtest` (chạy trong `go test ./...`) dùng `go list -deps -json` kiểm bảng trên cho mọi service, BFF, gateway (và template): `domain`, `contracts`, pkg thuần kiểm cả phụ thuộc bắc cầu; `app`, `api`/`consumer`, import chéo service kiểm import trực tiếp; vi phạm làm CI fail. Gói không khớp bố cục → test fail (không bỏ qua).
- Template `src/backend/templates/service` là service sống (biên dịch và test trong `go test ./...`, test đi trọn đường trên DB đã bootstrap + migrate với role thật): mẫu `sample` route OpenAPI → guard quyền theo bảng `routePermissions` (route thiếu quyền bị chặn 403, test bắt) → `idempotency` (route ghi) → validate request theo spec → handler `api` → command `app` → `uow.Do` → repository sqlc → outbox + audit; query → read sqlc → DTO. `go run ./tools/newservice -n <svc>` (tên `^[a-z][a-z0-9_]*$`) chép sang `services/<svc>/`, `contracts/openapi/<svc>.yaml`, kèm `services/<svc>/database/` (migration `audit_log`, `idempotency_key`, `outbox`/`inbox`, bảng mẫu + trạng thái đích, `embed.go`; bỏ qua `database/patterns/`), đổi `sample`/`Sample` theo tên service và chạy `go generate`.
- Service mới, ngoài khung sinh: image tự có trong `scripts/images.mjs` (suy từ `services/<svc>/cmd/<svc>`; CI/deploy build bằng bake, không sửa `deploy.yml`); khai service trong `deploy/apps.yaml` và cấu hình môi trường trong `deploy/ci/compose.yaml`; secret đích `DATABASE_URL`, `RABBITMQ_URL` (staging/production), `JWT_ISSUER` trong `deploy/apps.yaml`, OTLP/HTTP `:4318`; `scripts/deploy.mjs` sinh chuỗi kết nối dạng URL của pgx cho runtime và `--migrate`.
- Cấu hình binary Go: biến môi trường, trống thì đọc file Docker secret `/run/secrets/<TÊN>`: `DATABASE_URL` (role `<svc>_app`), `RABBITMQ_URL`, `JWT_ISSUER`, `MINIBOX_ENVIRONMENT`; `--migrate` dùng `MINIBOX_MIGRATOR_CONNECTION`. Cổng cố định `:8080`. Identity thêm `MFA_ENCRYPTION_KEY` (staging/production chỉ đọc từ Docker secret), `EMAIL_PROVIDER`/`EMAIL_SMTP_ADDRESS`/`EMAIL_FROM`, `AUTH_EMAIL_VERIFICATION_URL`, `AUTH_PASSWORD_RESET_URL`, `AUTH_PHONE_LOGIN`, `SOCIAL_<GOOGLE|FACEBOOK>_{PROVIDER,CLIENT_ID,CLIENT_SECRET}` (production từ chối `fake`).
- BFF (`bff/<app>/`) và `gateway/` theo cùng khuôn `cmd/` + `internal/`, không có `domain`; BFF gọi service bằng client Go sinh từ `contracts/openapi/<svc>.yaml`.
- `bff-admin` (#606): `internal/api` (server sinh từ `contracts/openapi/bff-admin.yaml`, phiên, kiểm Origin, dịch lỗi), `internal/clients/{identity,localization}` (client sinh), `internal/integrations/messages` (cache chuỗi giao diện, TTL 60 giây + `If-None-Match`, tự bỏ cache khi chính nó xuất bản/sửa locale). Phiên: cookie `__Host-minibox_admin` mã hoá AES-256-GCM (AAD = tên cookie; nonce | tag | bản mã, base64url), token sắp hết hạn (< 30 giây) được làm mới trước khi gọi service, các request đồng thời cùng refresh token gom một lần gọi identity và giữ kết quả 30 giây; identity tạm lỗi thì giữ phiên cũ. Lỗi trả RFC 9457 với `detail` dịch theo chuỗi `error.<mã>` (namespace `admin`) của locale request (cookie `minibox_locale` → `Accept-Language` → `vi`), thiếu chuỗi thì giữ câu của service; 401 (trừ `step_up_required`) xoá cookie. Request ghi phải có `Origin` = `ADMIN_ORIGIN`; `Idempotency-Key` của trình duyệt được chuyển tiếp, thiếu thì BFF sinh. Cấu hình: `IDENTITY_URL`, `LOCALIZATION_URL`, `ADMIN_ORIGIN`, `ADMIN_SESSION_KEY` (staging/production chỉ từ Docker secret), `BFF_ADDRESS` (mặc định `:8080`). Next admin chỉ còn UI: `proxy.ts` hỏi `GET /api/session` (chuyển tiếp cookie mới cho trình duyệt và cho Server Component), Server Component/Action gọi BFF qua `BFF_ADMIN_URL` kèm `cookie`, `accept-language`, `origin`; không có Caddy đứng trước (dev, e2e, compose CI) thì `proxy.ts` chuyển `/api/*` tới BFF.
- `bff-shop` (#607): cùng khuôn `bff-admin` (chép, không dùng chung gói): `internal/api` (server sinh từ `contracts/openapi/bff-shop.yaml`), `internal/clients/{identity,localization,catalog,content}` (catalog, content chỉ sinh route công khai cần dùng), `internal/integrations/messages`. Cookie AES-256-GCM giữ định dạng bản Next cũ: phiên `__Host-minibox_shop` (có `mfaRequired`: phiên chờ MFA chỉ gọi được `/api/auth/mfa`, chưa coi là đăng nhập, không làm mới token), luồng OAuth `__Host-minibox_oauth` (provider, state, PKCE verifier S256, locale; 10 phút), yêu cầu liên kết `__Host-minibox_link` (link token khi email Google/Facebook trùng tài khoản có sẵn; 10 phút). API: `GET /api/session` (`anonymous`/`mfa_pending`/`signed_in` + provider đang chờ liên kết), `GET /api/ui?locale=` (locale của trang chỉ theo URL, locale đang bật, chuỗi namespace `shop`, provider đang bật), `GET /api/storefront?locale=` (cây danh mục và bộ sưu tập công khai của catalog theo locale của trang, cho điều hướng và trang chủ, #519), `GET /api/search?locale=&q=&categoryId=&taxonId=&minPrice=&maxPrice=&inStock=&needsPrint=&hasFile=&sort=` (gọi catalog `/search` + `/search/facets`, gom biến thể theo sản phẩm, giá thấp nhất; cho trang danh mục/bộ sưu tập, #520), `GET /api/slug-redirects/{product|category|collection}/{slug}?locale=` (slug hiện hành của slug cũ, #520), `GET /api/products/{slug}?locale=` (catalog `/products/{slug}` + `/products/{id}/safety` + `/variants/{id}/supply` từng biến thể + content `GET /media?ids=`: chi tiết, thuộc tính tạo biến thể và thông số (thuộc tính mô tả) kèm nhãn, biến thể kèm giá/nhãn cung cấp/có file, ảnh ready theo thứ tự bộ ảnh, cảnh báo an toàn; #521), `GET /api/currencies` (tiền tệ hiển thị + tỷ giá của localization, #521), `POST /api/auth/{register,verify-email,resend-email,login,mfa,link-code,link-verify,forgot-password,reset-password,logout}`, `GET /api/auth/oauth/{provider}` và `/callback`, `GET /api/auth/oauth/fake` (chỉ khi `SHOP_OAUTH_FAKE=1`, production từ chối khởi động). Lỗi RFC 9457 giữ `code` để UI dịch (`auth.error.<mã>`), `detail` dịch theo chuỗi đó; chỉ xoá cookie phiên khi identity từ chối chính phiên; thân request ≤ 8 KiB; mọi response `no-store`. Cấu hình: `IDENTITY_URL`, `LOCALIZATION_URL`, `CATALOG_URL`, `CONTENT_URL`, `SHOP_ORIGIN`, `SHOP_SESSION_KEY` (staging/production chỉ từ Docker secret), `SHOP_OAUTH_GOOGLE_CLIENT_ID`, `SHOP_OAUTH_FACEBOOK_CLIENT_ID`, `SHOP_OAUTH_FAKE`, `MESSAGES_CACHE_TTL` (mặc định 1m), `BFF_ADDRESS`. Next shop chỉ còn UI: Server Component gọi BFF qua `BFF_SHOP_URL` kèm `cookie`, `accept-language`, `origin` cho dữ liệu theo khách; dữ liệu công khai (`/api/ui`, `/api/storefront`, `/api/search`, `/api/slug-redirects`, `/api/products`) gọi không kèm header, fetch giữ 60 giây (`SHOP_REVALIDATE_SECONDS`, e2e đặt 1), để trang ISR; `proxy.ts` hỏi `GET /api/session` khi có cookie phiên (chuyển cookie đã làm mới cho trình duyệt và Server Component) và chuyển `/api/*` tới BFF khi không có Caddy đứng trước. Next không còn consumer RabbitMQ; chuỗi vừa xuất bản tới shop sau TTL.

### 5.2 Bên trong gói

| Gói | Nội dung |
|---|---|
| `internal/domain` | Mỗi aggregate một file/thư mục con: struct với trường không export, constructor `New…` kiểm bất biến, method đổi trạng thái trả `error` (`*apperr.Error`) và gom domain event; bảng chuyển trạng thái tường minh; `errors.go` khai mã lỗi ổn định |
| `internal/app` | `command/`: struct input + `Validate()` + handler `func (h *X) Handle(ctx, in) (out, error)`; `query/`: input + DTO + handler; `ports.go`: interface nhỏ do app định nghĩa (repository riêng, read, adapter, clock) |
| `internal/store` | `queries/*.sql` (sqlc), `db/` (sinh), `<aggregate>_repo.go` (map row ↔ aggregate, `version` cho optimistic concurrency), `read.go` (query chiếu thẳng DTO) |
| `internal/api` | `gen/` (oapi-codegen), `server.go` cài interface sinh; mỗi handler: map request → input → gọi app → map output/lỗi |

### 5.3 Building blocks (`src/backend/pkg/`)

`pkg` chỉ chứa hạ tầng dùng chung, không nghiệp vụ. Chia hai nhóm theo chiều phụ thuộc (archtest kiểm, §5.1):

| Nhóm | Gói | Ai được import |
|---|---|---|
| Thuần (stdlib, không I/O, không thư viện ngoài) | `apperr`, `money`, `quantity`, `currentuser`, `authz` | mọi tầng, kể cả `domain` (`currentuser`, `authz` chỉ từ `app` trở ra) |
| Hạ tầng (pgx, HTTP, OTel, JWT) | `uow`, `audit`, `idempotency`, `authn`, `httpx`, `otelx`, `migrate`, `outbox`, `inbox` | `store`, `api`, `consumer`, `cmd`; `app` chỉ dùng `uow.Do` và `audit.Write` (chữ ký không lộ pgx) |

- `apperr`: `Error{Code, Kind, Detail, Details}`; Kind: validation, unauthorized, step_up_required, forbidden, not_found, conflict, failure. Không biết HTTP.
- `money`: `VND` (`int64` đồng), `Allocate` phân bổ phần dư lớn nhất, trung gian số nguyên lớn nên không tràn. `quantity`: số lượng không âm theo phần nghìn, đơn vị chuẩn hoá (trim, viết thường).
- `currentuser`: `User{ID, Kind, Permissions, AuthenticatedAt, AuthenticationMethods}` và `With`/`From` trên ctx; không phụ thuộc cách xác thực.
- `authn`: adapter JWT ES256 (kiểm `alg`/`iss`/`aud`/`exp`, xoay khoá), middleware ghi `currentuser.User` vào ctx; kiểu thư viện JWT không ra khỏi gói. Nguồn khoá là `KeySource`: `NewVerifier(issuer)` tải `<issuer>/.well-known/jwks.json` (cache 10 phút, kid lạ tải lại ngay; mọi lần tải cách nhau ≥ 30 giây và chỉ một request tải một lúc; JWKS lỗi thì dùng khoá cache tới 1 giờ rồi từ chối); identity dùng `NewVerifierWithKeys(issuer, keyRing)` để tự kiểm token của mình không qua HTTP.
- `authz`: hàm kiểm trên ctx trả `*apperr.Error`: `Authenticated` (kèm luật MFA: chỉ `customer` được miễn), `Permission(perm)`, `RecentMFA(maxAge)` (step-up), `Ensure(ctx, perm, scope)` trong handler `app`. Trên route bọc bằng `httpx.Guard(...)`.
- `httpx`: ánh xạ `apperr` → ProblemDetails RFC 9457 (`type = urn:minibox:error:<code>`, trường `code`), `WriteProblem`, `Guard`, `Recover`, health `/health/live|ready`.
- `uow`: `UnitOfWork.Do(ctx, func(ctx) error)` mở transaction pgx, commit một lần; `store` lấy transaction bằng `uow.Tx(ctx)`; `Do` lồng dùng chung transaction ngoài.
- `audit`: `Write(ctx, Entry)` vào `audit_log` trong `uow.Do`; actor = `currentuser` ID, chỉ là `system` khi ctx qua `audit.AsSystem` (job nền).
- `idempotency`: middleware `Idempotency-Key` (giữ chỗ trong cùng transaction với dữ liệu; trùng song song chờ rồi nhận kết quả lần đầu; cùng khoá khác nội dung → 409; route không bọc là opt-out).
- `outbox`: `Add(ctx, type, event)` ghi vào bảng `outbox` trong `uow.Do` (kèm `traceparent`); `Relay` đọc lô `FOR UPDATE SKIP LOCKED` theo thứ tự id, gửi qua `AMQPPublisher` (exchange fanout trùng tên sự kiện `<svc>.<Event>.v<n>`, `MessageId` = id, publisher confirm), lỗi thì backoff mũ tối đa 5 phút. `app` không import: định nghĩa port phát sự kiện, adapter ở `store` gọi `Add`.
- `inbox`: `Consumer` (queue bền bind vào các exchange, prefetch 1) chạy handler trong `uow.Do` với `audit.AsSystem`, khử trùng bằng bảng `inbox` theo message id; lỗi thì thử lại backoff mũ, quá `MaxAttempts` (5) → `<queue>.dead-letter`. Bảng `outbox`/`inbox` lấy từ mẫu `src/backend/templates/service/database/scripts/migrations/0003_outbox-inbox.sql`.
- `migrate` (§4.4), `otelx` (trace OTLP/HTTP, log JSON `slog` có `trace_id` và che dữ liệu nhạy cảm).
- Đa ngôn ngữ (§6.6): helper xác định locale, query bản dịch có fallback, bản sao danh sách locale nhận qua `localization.LocaleChanged`.
- `src/backend/internal/pgtest` (chỉ dùng trong test của module): PostgreSQL tạm (testcontainers-go); `ServiceDB` chạy `database/bootstrap/bootstrap.sql` thật để có role `<svc>_migrator`/`<svc>_app`.

### 5.4 Pattern

| Pattern | Cách dùng |
|---|---|
| CQRS | Command: handler tải aggregate qua repository → gọi method domain → `uow.Do` lưu. Query: không qua repository, read query sqlc chiếu thẳng ra DTO (không dựng aggregate). Hai phía cùng DB; chỉ dữ liệu liên service mới có read model riêng |
| Không mediator | Không thư viện mediator/pipeline. Thứ tự cố định thay pipeline: middleware HTTP (recover → trace/log → authn → `authz.Require` → `idempotency` cho route ghi) → handler `api` → `in.Validate()` → handler `app` (`authz.Ensure` sau khi tải bản ghi, scope lấy từ bản ghi đã tải, không từ input) → `uow.Do`. Không gọi `tx.Commit` tay ngoài `uow` |
| Repository | Interface nhỏ theo aggregate do `app` định nghĩa (`Get`, `GetForUpdate` dùng `SELECT … FOR UPDATE`, `Add`, `Update` với `version`, lệch → `apperr` conflict). Không repository generic, không lộ `pgx`/SQL ra `app`. Truy vấn đặc thù là method riêng của repository (vd. `StockRepo.Reserve`) |
| Unit of Work | `uow.Do` giữ một `pgx.Tx` dùng chung cho mọi repository trong một command (truyền qua `ctx`); cuối hàm: domain event → integration event vào outbox → audit → commit |
| Domain event / integration event | Domain event xử lý trong transaction; integration event (struct trong `contracts`) đi qua outbox ra RabbitMQ |
| Lỗi | Lỗi nghiệp vụ là `*apperr.Error` trả về, không `panic`; lỗi hạ tầng bọc `fmt.Errorf("…: %w", err)`. `api` ánh xạ sang RFC 9457; lỗi không phải `apperr` → 500 không lộ chi tiết |
| State machine | Mỗi chiều trạng thái BRD §6.3 có bảng chuyển tường minh trong aggregate; chuyển sai trả lỗi, chuyển đúng ghi lịch sử |
| Strategy | Interface nhỏ: phân bổ tiền/ưu đãi, quy tắc khuyến mãi, chọn hãng giao, đề xuất farm/kho |
| Adapter + fake | Mỗi provider ngoài một adapter kèm fake (§7.3) |
| Saga / process manager | Saga đặt hàng trong `order` (§2.2), trạng thái lưu DB |

Không áp dụng: event sourcing, DB đọc riêng (chưa cần ở < 100 đơn/ngày), ORM/query builder, repository/specification generic, DI container (ghép tay trong `main.go`), interface chỉ để mock khi chưa có hai cài đặt hoặc chưa cần fake.

## 6. Frontend và hợp đồng API

### 6.1 Cấu trúc

pnpm workspace gốc tại `src/frontend/` (`package.json`, `pnpm-workspace.yaml`, lockfile, `node_modules` chỉ ở đây): `apps/shop`, `apps/admin`, `packages/{ui,api-clients,config}`, `e2e/`. React 19, TypeScript `strict`. Trong mỗi app: `app/` chỉ chứa route và layout mỏng; `features/<miền>/{components, server (action + query gọi api-clients), schemas (zod)}`.

### 6.2 `shop`

App Router. Trang danh mục, sản phẩm, blog dùng SSR/ISR (revalidate 60 giây) cho SEO; giỏ, checkout, tài khoản render động. Để trang ISR được, root layout và khung shop không đọc cookie/phiên ở server (#520): `data-theme` đặt bằng script inline cố định trong `<head>` trước lần vẽ đầu, giao diện/tiền tệ/trạng thái đăng nhập đọc ở client sau hydrate (`/api/session`). Trang danh mục/bộ sưu tập: URL `/<tiền tố mục theo locale>/<slug>` (tiền tố là chuỗi `route.category`/`route.collection`/`route.product` của localization, vd. `danh-muc`/`categories`; đổi chuỗi là đổi URL), `generateStaticParams` rỗng + `revalidate = 60` (dựng theo yêu cầu đầu tiên); slug cũ `permanentRedirect` (308) qua `/api/slug-redirects`; HTML có kết quả không lọc, bộ lọc nằm ở query URL và gọi `/api/search` từ trình duyệt; dưới laptop bộ lọc ở sheet. Trang sản phẩm (#521) cùng route với tiền tố `route.product`: HTML ISR có chi tiết và biến thể chọn sẵn (biến thể mua được đầu tiên) và tem thông số; chọn biến thể ở trình duyệt bằng chip (biến thể chưa có giá/hết hàng không chọn được; mobile chọn trong sheet, nút mua dính đáy trên điều hướng dưới); giá VND kèm quy đổi ước tính theo cookie tiền tệ (`/api/currencies`). Bản tiếng Việt `/<tiền tố>/<slug>` nằm ở route `app/[locale]/[section]` (Next không cho hai tên segment động cùng cấp), trang xác thực của locale khác là route tĩnh `app/[locale]/(auth)/…`. Server Component/Action gọi `bff-shop` qua mạng nội bộ bằng client sinh sẵn, chuyển tiếp cookie phiên; Next không giữ token (§1.1). Mỗi thao tác ghi sinh một `Idempotency-Key` ở client và giữ nguyên khi retry.

### 6.3 `admin`

Domain riêng, `noindex`. Menu ba vùng theo BRD §13, lọc theo `perms` (chỉ để tiện; quyền thật do API kiểm). Bảng nhiều cột có chế độ thẻ/chi tiết trên màn hình nhỏ; màn hình tác nghiệp (quét mã, nhận hàng, QC) thiết kế mobile-first. Không ghi nghiệp vụ offline; form giữ nháp ở `localStorage`, hiện "chưa lưu", retry cùng idempotency key (BRD §5.2).

### 6.4 Design system (`packages/ui`)

- Token CSS variables (màu, chữ, khoảng cách, bo góc, độ sâu/bóng) với Tailwind CSS v4 và primitive Radix. Bộ nhận diện "Rừng sâu" (OPEN-08 đã chốt): xanh rừng + xương lạnh, tiêu đề Space Grotesk, chữ thường Be Vietnam Pro, mono JetBrains Mono, logo khối chữ M "Minibox.vn". Quy tắc dùng: `docs/design-system.md`.
- Breakpoint: mobile < 640, tablet 640–1023, laptop 1024–1535, desktop lớn ≥ 1536; giới hạn độ dài dòng ~75 ký tự. Mobile có điều hướng dưới, safe area, sheet cho biến thể/bộ lọc (BRD §5.2).
- Không dùng Storybook; mỗi app có route `/design` làm trang demo component và responsive.
- 3D: three.js qua react-three-fiber, tải lười, chỉ ở trang chủ, bộ sưu tập và viewer sản phẩm; luôn có ảnh/video dự phòng; lỗi 3D không chặn mua hàng (BRD §5.1). Cảnh 3D thật ở M6.

### 6.5 Hợp đồng API

- **Spec-first** (CR #595): OpenAPI 3.1 viết tay ở `contracts/openapi/<svc>.yaml` (service) và `contracts/openapi/{bff-shop,bff-admin,gateway}.yaml` là nguồn sự thật. `oapi-codegen` sinh interface server + type vào `internal/api/gen/` của chủ hợp đồng, và client Go cho bên gọi (BFF gọi service); không sửa tay code sinh.
- Code sinh (#602): mỗi gói sinh có `generate.go` chứa `//go:generate go tool oapi-codegen -config oapi-codegen.yaml <đường dẫn tương đối tới contracts/openapi/<x>.yaml>`, file ra đuôi `.gen.go`. Server: `services/<svc>/internal/api/gen/` (`types`, `std-http-server`, `strict-server`); client: `bff/<app>/internal/clients/<svc>/` (`types`, `client`). `oapi-codegen` ghim bằng chỉ thị `tool` trong `go.mod`. `tools/codegencheck` (`go test`, job Go) kiểm mọi spec sinh được server + client và `go generate ./...` không đổi `*.gen.go` đã commit.
- Request được validate theo spec bằng middleware `kin-openapi` trước khi tới handler.
- Client TS sinh bằng `openapi-typescript` + `openapi-fetch` vào `src/frontend/packages/api-clients`, **chỉ từ OpenAPI của BFF** (frontend không gọi thẳng service).
- CI fail khi: code sinh lệch spec (sinh lại khác bản đã commit); thay đổi phá vỡ so với `develop` (`oasdiff`) mà chưa tăng phiên bản API; client sinh lại khác bản đã commit.
- Lỗi theo RFC 9457 với `type` ổn định; BFF Go ánh xạ `type` sang thông báo theo locale (chuỗi từ `localization`).
- **Hợp đồng mẫu M0**: OpenAPI của `identity` + sự kiện `identity.AccountRegistered.v1` (JSON Schema), client sinh tự động được `admin` dùng thật.

### 6.6 Bảo mật web và ngôn ngữ

- CSP với hash SHA-256 cho script inline cố định (script đặt giao diện của shop) thay vì nonce: nonce của Next buộc render động mỗi request, không dùng được với trang ISR (#520). HSTS, `frame-ancestors 'none'`. Chống CSRF: cookie `SameSite=Lax` + kiểm tra `Origin` ở BFF (bff-shop, bff-admin); Server Action đã kiểm origin sẵn.

Đa ngôn ngữ, múi giờ, tiền tệ hiển thị (CR #387):

- **Locale cấu hình trong DB**: bảng `locale` của `localization` (mã BCP 47, tên, bật/tắt, thứ tự, locale fallback). Admin thêm ngôn ngữ không cần sửa code/deploy; seed khởi đầu `vi` + `en`. `vi` là mặc định và fallback cuối. Không cột/enum/kiểu cố định theo ngôn ngữ — bản dịch là dòng khóa `(…, locale)`.
- **Chuỗi giao diện** thuộc `localization` (key, namespace, locale; nháp → xuất bản, có audit). BFF shop/admin nạp chuỗi theo locale qua API, cache và làm mới khi xuất bản; frontend không có file JSON/messages chuỗi.
- **Nội dung nghiệp vụ** (sản phẩm, bài viết, banner/menu/trang chính sách) dịch trong chính service sở hữu bằng bảng `<bảng>_translation` (khóa gồm `locale`), làm cùng mốc của service đó (M1 `catalog`, M6 `content`). Service khác giữ bản sao danh sách locale qua sự kiện `localization.LocaleChanged`.
- **Chọn locale**: URL → cookie → `Accept-Language` → fallback → `vi`. Truy vấn bản dịch đi theo chuỗi fallback của locale; thiếu hết thì dùng bản `vi`.
- **Múi giờ**: DB giữ `timestamptz` (UTC). Tài khoản chọn múi giờ (mặc định `Asia/Ho_Chi_Minh`); khách chưa đăng nhập theo trình duyệt. Mốc nghiệp vụ tính theo múi giờ cửa hàng (§2.5).
- **Tiền tệ chỉ hiển thị**: giao dịch, sổ tiền/xu, hóa đơn vẫn VND (`bigint`). Giá quy đổi theo tỷ giá lưu ở `localization`, ghi rõ là ước tính; đổi tiền tệ không đổi URL.
- **SEO đa ngôn ngữ** (shop, CMS):
  - URL theo thư mục con: `vi` ở gốc `/`, locale khác có tiền tố `/<locale>/` (`/en/`, `/ja/`…). Một URL = một ngôn ngữ; không đổi nội dung theo cookie/IP trên cùng URL, không tự redirect theo `Accept-Language`/IP (chỉ gợi ý đổi ngôn ngữ bằng banner).
  - Slug dịch theo ngôn ngữ; đổi slug lưu lịch sử và redirect 301 về slug mới.
  - SSR/ISR với nội dung đã dịch trong HTML; `<html lang>` đúng locale; ISR làm mới khi xuất bản bản dịch.
  - `hreflang` cho mọi locale đã xuất bản + `x-default` (trỏ bản `vi`); `canonical` tự trỏ chính nó theo locale. Chỉ locale có bản dịch đã xuất bản vào `hreflang`/sitemap; trang đang hiển thị fallback đặt `noindex`.
  - Sitemap theo locale kèm `xhtml:link` alternate; `og:locale`/`og:locale:alternate`; JSON-LD (Product, Article, BreadcrumbList) dịch theo locale, `priceCurrency` VND.
  - Test tự động: hreflang hai chiều, canonical, sitemap hợp lệ, `noindex` trang fallback; ngưỡng LCP/INP/CLS của shop (§10) giữ nguyên.
- **Mốc**: M0 hạ tầng locale/timezone/currency + chuỗi UI từ DB cho shop/admin + tùy chọn locale/múi giờ của tài khoản (`identity`, `GET|PUT /me/preferences`) và `GET /currencies` (tỷ giá hiện hành); M1 dịch nội dung `catalog`; M6 bài viết/banner/menu (`content`).

## 7. File, tìm kiếm, tích hợp ngoài

### 7.1 File (SeaweedFS, API S3)

- Bucket theo service: `catalog-files` (file in, riêng tư), `catalog-preview` (model xem trước tối ưu, tách khỏi file in), `catalog-evidence` (bằng chứng nguồn/giấy phép); `content-media` (công khai); `farm-evidence`, `inventory-evidence`, `payment-evidence`, `order-evidence`; `support-attachments`. Mỗi service có S3 credential chỉ trên bucket của mình.
- Upload: service sở hữu kiểm quyền → presigned PUT có giới hạn dung lượng/loại → file vào prefix `quarantine/` → kiểm định dạng thật + quét ClamAV → mới chuyển sang dùng được. Ảnh công khai được mã hóa lại bằng libvips (`govips`, MIT), xóa EXIF/GPS, sinh sẵn các kích thước.
- File số: mỗi phiên bản bất biến, có SHA-256. Hồ sơ nguồn: chủ sở hữu, URL, giấy phép, ảnh bằng chứng lúc nhận, phạm vi, yêu cầu ghi công; ba quyền tách riêng: in để bán, phân phối file, cấp quyền in-bán cho người mua (BRD §4.2).
- Tải riêng tư: `catalog` kiểm quyền tải còn hiệu lực → presigned GET 5 phút, `Content-Disposition: attachment` (CFG-21). Mỗi lần cấp link ghi log tải (báo cáo không coi lượt tải là doanh số). Giới hạn tốc độ thích ứng theo tài khoản/IP, không giới hạn tổng lượt. Hoàn tiền → thu hồi quyền, không cấp link mới; không tuyên bố xóa được bản khách đã tải (BR-AFT-03).
- Media công khai qua Caddy, cache header dài, tên file theo hash nội dung. Đường dẫn các bản của ảnh lấy qua `GET /media?ids=` của content (công khai, chỉ ảnh ready, tối đa 50 id; bff-shop gọi cho trang sản phẩm, #521).

### 7.2 Tìm kiếm (trong `catalog`)

- Bảng `search_document` cập nhật trong cùng transaction với xuất bản/gỡ, chỉ chứa biến thể `published`; bản nháp/file bị gỡ không thể lọt vào kết quả (BRD §5.3).
- Truy vấn: khớp SKU chính xác trước → văn bản chuẩn hóa (`unaccent` + lower) bằng GIN trigram → gợi ý theo `similarity`. Bộ lọc/facet bằng SQL; `categoryId` gồm sản phẩm của danh mục con chưa xoá (CTE đệ quy), `taxonId` lọc bộ sưu tập/thẻ; hit có slug sản phẩm theo locale (#520).
- Bộ lọc "có sẵn" dùng read model tồn khả dụng từ sự kiện `inventory` (có độ trễ ngắn); checkout luôn kiểm tồn thật.
- Ngưỡng p95 ≤ 300 ms với 5.000 SKU; không đạt thì chuyển Meilisearch.

### 7.3 Tích hợp ngoài (interface theo loại provider, chưa chọn provider)

| Cổng | Service | Hiện tại | Chờ |
|---|---|---|---|
| VietQR | `payment` | Sinh chuỗi VietQR (EMVCo/Napas) cục bộ | — |
| Dữ liệu giao dịch ngân hàng | `payment` | Interface webhook + polling, xác minh HMAC, khử trùng theo mã giao dịch provider. Trước khi có provider: Tài chính xác nhận thủ công kèm bằng chứng; ảnh chụp chuyển khoản không tự động là tiền vào | OPEN-04 |
| Email | `support` | Interface; dev dùng SMTP + Mailpit | OPEN-04 |
| GHN / GHTK / SPX | `inventory` | Adapter theo hãng (báo giá, tạo vận đơn, webhook theo dõi, nhập đối soát COD); SPX tắt bằng cờ | OPEN-05 |
| Hóa đơn điện tử | `finance` | Interface; timeout/gửi trùng → tra cứu trước khi phát hành lại (BRD §11) | OPEN-04, OPEN-06 |
| Google / Facebook | `identity` | Cần app thật theo môi trường | Tài khoản dev |

- Mỗi adapter có fake cho dev/test. Production **từ chối khởi động** nếu một cổng đang bật mà trỏ vào fake (BRD §15 điều kiện 3). Có adapter không tự bật kênh `LATER` (BRD §18).
- Gọi ra ngoài có timeout + circuit breaker; chỉ retry thao tác idempotent. Lời gọi ra nằm trong adapter của service sở hữu (`internal/integrations/<provider>/`), không qua gateway.
- **Gateway inbound** (`src/backend/gateway`, CR #595): điểm vào duy nhất cho webhook/callback của bên thứ ba và API đối tác. Mỗi provider một route `/<provider>/...` với cách xác thực riêng (HMAC trên raw body, allowlist IP, API key đối tác có quota). Thứ tự xử lý: xác thực → lưu raw body + header vào `gateway.webhook_inbox` (append-only, để audit và replay) → khử trùng theo mã sự kiện của provider (unique) → chuẩn hoá thành lệnh có hợp đồng ở `contracts/events/` → publish qua outbox tới service sở hữu → trả 2xx. Chữ ký sai → 401, không lưu payload. Gateway không chứa nghiệp vụ và không gọi REST đổi trạng thái service. Dựng khi cổng đầu tiên cần webhook (dữ liệu ngân hàng hoặc hãng giao); trước đó không có service `gateway`.
- `order` có cờ `ordering_paused`: admin bật khi dịch vụ trọng yếu sập → shop hiện thông báo, ngừng nhận đơn mới; bật/tắt có audit (BRD §15 điều kiện 8).

## 8. Repo, môi trường và vận hành

### 8.1 Cấu trúc repo

```
minibox/                             # root sạch: không package.json, không node_modules
├─ src/
│  ├─ frontend/                      # toàn bộ TypeScript/Next.js; pnpm workspace gốc
│  │  ├─ package.json  pnpm-workspace.yaml  pnpm-lock.yaml
│  │  ├─ apps/{shop,admin}/
│  │  ├─ packages/{ui,api-clients,config}/
│  │  └─ e2e/                        # Playwright toàn hệ thống
│  └─ backend/                       # toàn bộ Go, một module (CR #595)
│     ├─ go.mod  go.sum
│     ├─ pkg/                        # building blocks dùng chung (§5.3)
│     ├─ services/<svc>/             # cmd/ contracts/ internal/{domain,app,store,api}/ (§5.1)
│     │  └─ database/                # một schema = một service, kiểu SQL Server Database Project (§4.4)
│     │     ├─ tables/ views/ functions/ stored-procedures/ security/
│     │     └─ scripts/{pre-deployment,migrations,post-deployment}/
│     ├─ bff/{shop,admin}/           # cmd/ internal/
│     ├─ gateway/                    # khi có webhook bên ngoài đầu tiên (§7.3)
│     ├─ templates/service/          # khung service mới (§5.1); database/patterns/ = mẫu SQL chép tay
│     └─ tools/                      # archtest, newservice
├─ database/                         # phần dùng chung: bootstrap (schema, role), seed, test schema
│  ├─ bootstrap/
│  ├─ seed/demo/
│  └─ tests/
├─ contracts/{openapi,events}/       # hợp đồng chung frontend ↔ backend, service ↔ service
├─ deploy/                           # compose, Caddy, OTel/Grafana, pgBackRest/restic, deploy.sh
├─ scripts/                          # lệnh chuẩn: test / accept / e2e / dev (.mjs, Node thuần)
├─ docs/                             # README (mục lục), business-requirements.md, technical-spec.md
└─ .github/
```

- `database/` là nơi duy nhất chứa DDL. `internal/store` chỉ chứa query/repository.
- `go.mod` nằm ở `src/backend/` nên lệnh `go` chạy từ thư mục đó (hoặc qua `scripts/`); lệnh pnpm chạy trong `src/frontend/`. Mỗi service/BFF/gateway là một binary, một image.
- `src/frontend/` không tham chiếu `src/backend/`; hai bên gặp nhau qua `contracts/openapi` → `packages/api-clients`. Service ↔ service qua `contracts/` và gói `services/<svc>/contracts`.

### 8.2 Môi trường

- **dev**: máy lập trình viên, `deploy/compose.yaml` + `deploy/dev/compose.yaml` (PostgreSQL, RabbitMQ, SeaweedFS, ClamAV, Mailpit, service với adapter fake, 2 app).
- **staging** và **production**: homeserver, mỗi môi trường một Compose project riêng (network, volume, DB, vhost RabbitMQ, thư mục secret riêng). Một Caddy chung route theo hostname. Staging chỉ vào qua Tailscale, không khách thật, không bị index.
- Ingress production: mở cổng hoặc Cloudflare Tunnel nếu CGNAT (chờ OPEN-02); thiết kế hỗ trợ cả hai.
- Compose: `deploy/compose.yaml` chứa phần chung (image, volume, health check); mỗi môi trường một thư mục `deploy/<env>/` (`compose.yaml` đặt tên cụm, `container_name`, cổng; `.env.example`). Cấu hình dùng chung giữa môi trường (Caddy, OTel/Grafana, backup) để ở thư mục riêng dưới `deploy/` khi tới task đó. Đặt tên: cụm (Compose project) `minibox-<env>`; dịch vụ `<layer>-<tên>` với layer ∈ `frontend|backend|database|infra|observability` (vd. `database-postgres`, `infra-rabbitmq`, `backend-identity`); container `minibox-<env>-<layer>-<tên>`. Dev mở cổng trên `127.0.0.1`, giá trị mặc định ghi đè được bằng `deploy/dev/.env` (mẫu `deploy/dev/.env.example`).

### 8.3 Deploy

- PR → build + test. Merge `develop` → build image một lần, tag theo commit, đẩy GHCR → tự deploy staging.
- Release lên `main` → dùng lại đúng digest đã chạy staging, gắn tag `vX.Y.Z` → deploy production qua GitHub Environment `production` (owner duyệt).
- Job deploy vào tailnet bằng khóa Tailscale tạm thời có tag, SSH chạy `deploy/deploy.sh <env> <tag>`: pull → (production) backup incremental pgBackRest → bootstrap DB → `--migrate` từng service (lỗi thì dừng) → `compose up -d` → chờ `/health/ready` mọi service → không đạt thì quay về tag cũ (an toàn nhờ expand/contract).

### 8.4 Secret

`/srv/minibox/<env>/secrets/` (root, quyền `600`), mount dạng Docker secret file. Repo chỉ có `.env.example`. GitHub chỉ giữ khóa Tailscale và khóa SSH deploy.

### 8.5 Observability

- OpenTelemetry SDK (Go: `otelhttp`, `otelpgx`, propagator AMQP trong `pkg/otelx`; Next.js) → OTel Collector → Loki (log), Tempo (trace), Prometheus (metric) → Grafana. Một bộ chung, nhãn `env`; Grafana chỉ qua Tailscale.
- Trace truyền qua header RabbitMQ; theo được một đơn qua mọi service.
- Log JSON có `trace_id`; không ghi mật khẩu, token, OTP; che một phần email/số điện thoại.
- Lưu: log 30 ngày, trace 7 ngày, metric 90 ngày (trần 10 GB); file log Docker mỗi container xoay vòng 5 × 10 MB. Cấu hình ở `deploy/observability/`; log đi qua stdout → file json-file → Collector, không qua OTLP.
- Cảnh báo (email + Telegram): service không phản hồi > 2 phút, DLQ có message, outbox tồn > 5 phút, backup/WAL archive lỗi, đĩa > 80%, chứng chỉ sắp hết hạn. Thêm uptime check miễn phí bên ngoài.

### 8.6 Backup và DR

- PostgreSQL bằng pgBackRest: full hằng tuần, diff hằng ngày, WAL archive `archive_timeout = 300s`. repo1 đĩa cục bộ (nên là đĩa khác, chờ OPEN-02), repo2 ngoài nhà qua API S3 (chờ OPEN-03). Giữ 2 bản full, 14 ngày PITR.
- restic mỗi giờ cho dữ liệu SeaweedFS và thư mục secret, mã hóa, đẩy ra ngoài nhà.
- Restore thử tự động hằng tuần vào container tạm: đếm bản ghi, checksum bảng sổ, migration chạy lại không đổi; kết quả thành metric có cảnh báo.
- Diễn tập DR toàn phần hằng quý (thủ công): dựng lại trên máy sạch, bấm giờ so với RTO.
- Khi OPEN-03 chưa chốt: **chưa đạt điều kiện DR mở bán** (BRD §15 điều kiện 6).

### 8.7 Comment tài liệu

- Viết bằng tiếng Việt, mô tả *ý nghĩa/hợp đồng* (làm gì, điều kiện, lỗi trả về), không chép lại tên hay kiểu. Không bắt buộc với test và file cấu hình.
- **Backend**: doc comment chuẩn Go cho mọi identifier exported ở gói không phải test: câu đầu bắt đầu bằng tên identifier (`// Allocate chia …`), nêu điều kiện, lỗi trả về (mã `apperr`) và tác dụng phụ; mỗi gói có `// Package <tên> …`. Lint `revive` (rule `exported`, `package-comments`) trong CI chặn thiếu comment.
- **Frontend**: chuẩn TSDoc cho mọi export (function, component, class, interface, type, enum, hằng): câu tóm tắt; `@param name - mô tả` (tên không có dấu chấm, mô tả prop của object trong câu); `@returns`; `@throws`; `@remarks`/`@example` khi cần. ESLint (`@minibox/config/eslint`) chặn thiếu comment (`jsdoc/require-jsdoc`, `jsdoc/require-description`) và sai cú pháp (`tsdoc/syntax`).
## 9. Test và lệnh chuẩn

### 9.1 Tầng test

| Tầng | Công cụ | Phạm vi | Chạy khi |
|---|---|---|---|
| Unit | `go test` (table-driven); `rapid` cho bất biến tiền/xu | `internal/domain` (aggregate, máy trạng thái, `money`, phân bổ, FIFO lô xu), handler `internal/app` với fake port | Mọi PR |
| Architecture | `tools/archtest` (`go list -deps`) + `internal/` của Go | Luật phụ thuộc layer và giữa service (§5.1) | Mọi PR |
| Integration | testcontainers-go (PostgreSQL 18, RabbitMQ) | Repository/UoW/outbox trên DB thật đã bootstrap + migrate với role thật; endpoint qua `httptest.Server` dựng từ router thật; consumer idempotent | Mọi PR |
| Database | Testcontainers (`database/tests`) | Migrate DB sạch, nâng cấp từ release trước, chạy lại; quyền chéo schema; bảng append-only chặn UPDATE/DELETE | Mọi PR |
| Contract | `oasdiff`, JSON Schema | OpenAPI lệch/phá vỡ; message phát ra khớp schema; client TS lệch | Mọi PR |
| Frontend | Vitest + Testing Library, `tsc`, ESLint | Component, schema zod, server action với API giả | Mọi PR |
| E2E | Playwright (Chromium; thêm WebKit mobile khi kiểm thiết bị) | Luồng xuyên hệ thống trên stack Compose với adapter fake | PR: smoke; merge `develop`: đầy đủ trên staging |

### 9.2 Quy ước nghiệm thu omi

AC thứ i của issue #p ↔ test có tên chứa chuỗi chữ thường `ac<p>_<i>`: Go: `func Test_ac42_1_<mo_ta>(t *testing.T)` hoặc subtest `t.Run("ac42_1 …")` (`accept` chạy `go test -run 'ac42_'` cho test cấp cao và `-run '/ac42_'` cho subtest); script Node `test("ac42_1 …")` (`node:test`); Playwright `test('ac42_1 …')`. Một test có thể phủ nhiều AC. AC không tự động hóa được ghi `[manual]`.

### 9.3 Lệnh chuẩn (`scripts/*.mjs` ở root, Node thuần không dependency; chạy trên Windows và Linux; cần Docker)

| Lệnh | Việc |
|---|---|
| `node scripts/test.mjs [nhóm...]` | Build + toàn bộ test: unit, architecture, integration, database, contract, frontend. Exit ≠ 0 khi lỗi. Không tham số = nhóm `scripts` + `contracts` + `go` + `frontend`; có tham số chỉ chạy nhóm đó (`scripts`, `contracts` = phá vỡ hợp đồng + client TS, `go` = `go vet ./...` + `go test ./...`, `frontend`, `e2e`) — mỗi job CI chạy một nhóm; job `go` chạy ma trận ubuntu/windows |
| `node scripts/check.mjs [base]` | Check nhanh cho vòng sửa (omi `check`): lint + typecheck + test của phần đổi so với `origin/develop` (mọi file `src/backend/**` → nhóm `go` cả module, migration `src/backend/services/*/database/**` thêm `database/tests`; frontend → lint/typecheck/test; script/database/deploy/workflow → `node --test` tương ứng; hợp đồng → test hợp đồng + `go`). Chỉ docs/`*.md` → không chạy gì; file không phân loại được → chạy toàn bộ. `--ci` in output cho job `changes` |
| `node scripts/accept.mjs <n>` | `go test -run 'ac<n>_' -v ./...` + `go test -run '/ac<n>_' -v ./...` (subtest; in tên test) + `node --test` lọc `ac<n>_` (gồm `database/tests`) + `playwright test -g "ac<n>_" --reporter=list` trong `src/frontend`, in tên test. Không có test khớp không tính là lỗi (omi phán quyết) |
| `node scripts/e2e.mjs` | Toàn bộ Playwright (`src/frontend/e2e`) |
| `node scripts/dev.mjs` | Compose môi trường dev |

Cấu hình omi: `OMI_CLI init --repo-dir minibox --test-cmd "node scripts/test.mjs" --accept-cmd "node scripts/accept.mjs {n}"`; `.omi/project.json` → `commands.check = "node scripts/check.mjs"` (omi ≥ 0.6.2 dùng cho `check`, `commands.test` vẫn là bộ đầy đủ).

CI (`.github/workflows/ci.yml`, #539): mọi PR và push `main`; push `develop` chỉ chạy job `go` để lưu cache Go ở nhánh mặc định (#637: key theo run, restore-keys theo `go.sum`, go test dùng lại kết quả gói không đổi), không kiểm lại code đã kiểm ở PR. Job `changes` (`check.mjs --ci`) → các job song song `backend`, `frontend`, `scripts`, `e2e`, `images` có `if:` theo output; PR chỉ docs/`*.md`/`.github/ISSUE_TEMPLATE/**` thì job nặng skipped (= pass); sửa `.github/workflows/**` thì chạy đủ. Không dùng `paths` cấp workflow. Thời gian chờ ≈ job chậm nhất.

## 10. Ngưỡng phi chức năng

| Nhóm | Chỉ số và ngưỡng | Cách đo |
|---|---|---|
| Hiệu năng API | Đọc p95 ≤ 300 ms; ghi p95 ≤ 800 ms ở 10 rps | k6 trên staging |
| Saga đặt hàng | Tạo đơn → giữ xong hoặc từ chối p95 ≤ 5 s | Trace Tempo |
| Năng lực | Đỉnh 5 rps checkout liên tục 10 phút; 0 oversell, 0 trừ xu hai lần | k6 + kiểm tra bất biến |
| Tìm kiếm | p95 ≤ 300 ms với 5.000 SKU | k6 |
| Web shop | LCP ≤ 2,5 s, INP ≤ 200 ms, CLS ≤ 0,1 (p75, mobile 4G) | Lighthouse CI |
| Accessibility | WCAG 2.2 AA cơ bản (bàn phím, tương phản, nhãn); 0 lỗi nghiêm trọng | axe trong Playwright |
| Bảo mật | 0 truy cập chéo schema; 0 PII/secret trong log; không còn lỗ hổng high/critical chưa xử lý khi release | Test DB, test log, Dependabot + `govulncheck ./...` + `pnpm audit` |
| Tính đúng tiền/xu | Tổng phân bổ = tổng tiền vào; số dư xu = tổng sổ; sai lệch → cảnh báo | Test bất biến + job đối chiếu hằng ngày |
| Sẵn sàng | 99,0%/tháng trừ bảo trì báo trước (`PROPOSED`, chờ PO); không cam kết 24/7 | Uptime check ngoài |
| DR | RPO ≤ 1 giờ (thiết kế ~5 phút); RTO 4–8 giờ | Restore thử hằng tuần, diễn tập hằng quý |
| CI | PR ≤ 15 phút | Lịch sử Actions |

## 11. Điểm còn chờ ảnh hưởng kỹ thuật

| OPEN | Ảnh hưởng | Thiết kế để không bị chặn |
|---|---|---|
| OPEN-01 | Bộ CFG | Bảng CFG có lịch hiệu lực; giá trị BRD §14 chỉ dùng ở dev/staging |
| OPEN-02 | Cấu hình server, CGNAT, đĩa thứ hai, UPS | Ingress mở cổng hoặc Cloudflare Tunnel; giới hạn tài nguyên container cấu hình được |
| OPEN-03 | Đích backup ngoài nhà | pgBackRest/restic trỏ S3 bất kỳ; chưa có → chưa đạt DR |
| OPEN-04 | Provider ngân hàng, email, hóa đơn | Interface + fake; production từ chối fake; xác nhận tiền thủ công có bằng chứng |
| OPEN-05 | GHN/GHTK/SPX | Adapter theo hãng; SPX tắt bằng cờ |
| OPEN-06 | Thuế, hóa đơn, PII, Minixu, bản quyền | Không mã hóa cứng chính sách; thời gian lưu PII và nội dung điều khoản là cấu hình chờ duyệt |
| OPEN-07 | Đăng nhập bằng số điện thoại | Tắt bằng cờ |
| OPEN-08 | Logo, màu, font, asset 3D | Token tạm trong `packages/ui` |
| OPEN-09 | Bảo hành theo nhóm | Chính sách bảo hành là dữ liệu cấu hình theo nhóm, snapshot khi mua |
