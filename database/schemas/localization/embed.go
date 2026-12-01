// Package database nhúng script migration của service localization (spec §4.4) cho chế độ --migrate của binary.
//
// Trong template file này nằm ở templates/service/database; tools/newservice chép cả thư mục sang
// database/schemas/<svc>/ (module minibox/database/schemas) cùng các file trạng thái đích tables/, security/…
package database

import "embed"

// Scripts là thư mục scripts/ (pre-deployment, migrations, post-deployment) với đường dẫn giữ nguyên, đưa vào migrate.Migrate.
//
//go:embed scripts
var Scripts embed.FS
