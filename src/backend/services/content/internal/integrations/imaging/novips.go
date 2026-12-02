//go:build !vips

package imaging

import (
	"errors"

	"minibox/services/content/internal/app"
)

// NewVips báo binary build không có libvips (thiếu -tags vips); cmd/content chỉ cho dùng Fake ở môi trường dev.
func NewVips() (app.MediaImageProcessor, error) {
	return nil, errors.New("imaging: binary build không có libvips (go build -tags vips, CGO_ENABLED=1)")
}
