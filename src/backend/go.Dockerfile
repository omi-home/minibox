# Image chung cho mọi binary Go: service, BFF, gateway (CR #595, spec §8.3). Build từ gốc repo:
#   docker build -f src/backend/go.Dockerfile --build-arg TARGET=services/identity/cmd/identity -t minibox/backend-identity .
# TARGET = đường dẫn gói main trong src/backend. Chạy song song src/backend/Dockerfile (.NET) đến khi gỡ .NET (#610).
# LIBVIPS=1 (content): build CGO với -tags vips trên libvips của Alpine, chạy test cần libvips trước khi build, image chạy cài
# vips + vips-heif + libheif-aom (mã hoá AVIF).
# Base ghim digest; nâng cấp: docker buildx imagetools inspect <image:tag> rồi thay digest (phiên bản golang khớp go.mod; Alpine
# của image chạy khớp Alpine của golang để libvips lúc chạy cùng bản lúc build).

FROM golang:1.27.2-alpine@sha256:f92b6ef800e499660581efdabdf25d9d817a9d124eaf900924f0504e7e27e12d AS build
ARG TARGET
ARG LIBVIPS=
RUN if [ -n "$LIBVIPS" ]; then apk add --no-cache build-base vips-dev vips-heif libheif-aom; fi
WORKDIR /repo/src/backend
# --migrate nhúng database/schemas/<svc>/scripts bằng embed.FS (spec §4.4): module minibox/database/schemas được go.mod
# replace tới ../../database/schemas nên phải có trước go mod download.
COPY database/schemas /repo/database/schemas
COPY src/backend/go.mod src/backend/go.sum* ./
RUN go mod download
COPY src/backend .
# Không libvips: binary tĩnh (CGO tắt). Có libvips: test bộ xử lý ảnh thật (gói duy nhất có test cần libvips) rồi build CGO.
RUN test -n "$TARGET" && if [ -n "$LIBVIPS" ]; then \
      CGO_ENABLED=1 go test -tags vips ./services/content/internal/integrations/imaging/ && \
      CGO_ENABLED=1 go build -tags vips -trimpath -ldflags="-s -w" -o /out/app "./$TARGET"; \
    else CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app "./$TARGET"; fi

FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
# tzdata: múi giờ cửa hàng (Asia/Ho_Chi_Minh, spec §2.5); ca-certificates: gọi HTTPS ra ngoài (adapter provider).
ARG LIBVIPS=
RUN apk add --no-cache ca-certificates tzdata && if [ -n "$LIBVIPS" ]; then apk add --no-cache vips vips-heif libheif-aom; fi
COPY --from=build /out/app /app/app
# Cùng uid với user app của image .NET (deploy.mjs BACKEND_UID): file Docker secret quyền 400 thuộc uid này.
USER 1654:1654
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=5 CMD wget -q -O /dev/null http://127.0.0.1:8080/health/ready || exit 1
ENTRYPOINT ["/app/app"]
