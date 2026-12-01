# Image chung cho mọi binary Go: service, BFF, gateway (CR #595, spec §8.3). Build từ gốc repo:
#   docker build -f src/backend/go.Dockerfile --build-arg TARGET=services/identity/cmd/identity -t minibox/backend-identity .
# TARGET = đường dẫn gói main trong src/backend. Chạy song song src/backend/Dockerfile (.NET) đến khi gỡ .NET (#610).
# Base ghim digest; nâng cấp: docker buildx imagetools inspect <image:tag> rồi thay digest (phiên bản golang khớp go.mod).

FROM golang:1.27.2-alpine@sha256:f92b6ef800e499660581efdabdf25d9d817a9d124eaf900924f0504e7e27e12d AS build
ARG TARGET
# CGO tắt mặc định (binary tĩnh); service cần libvips (content) bật CGO_ENABLED=1 và tự thêm thư viện.
ARG CGO_ENABLED=0
WORKDIR /repo/src/backend
# --migrate nhúng database/schemas/<svc>/scripts bằng embed.FS (spec §4.4): module minibox/database/schemas được go.mod
# replace tới ../../database/schemas nên phải có trước go mod download.
COPY database/schemas /repo/database/schemas
COPY src/backend/go.mod src/backend/go.sum* ./
RUN go mod download
COPY src/backend .
RUN test -n "$TARGET" && CGO_ENABLED=$CGO_ENABLED go build -trimpath -ldflags="-s -w" -o /out/app "./$TARGET"

FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
# tzdata: múi giờ cửa hàng (Asia/Ho_Chi_Minh, spec §2.5); ca-certificates: gọi HTTPS ra ngoài (adapter provider).
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /out/app /app/app
# Cùng uid với user app của image .NET (deploy.mjs BACKEND_UID): file Docker secret quyền 400 thuộc uid này.
USER 1654:1654
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=5 CMD wget -q -O /dev/null http://127.0.0.1:8080/health/ready || exit 1
ENTRYPOINT ["/app/app"]
