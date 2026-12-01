package domain

import (
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Giới hạn của file số (khớp CHECK ở digital_file, file_source).
const (
	DigitalFileNameMaxLength = 200
	FileSourceTextMaxLength  = 1000
)

// Loại nguồn thiết kế của file (giá trị cột file_source.kind, BRD §4.2).
const (
	// SourceOwn: tự thiết kế, cửa hàng có mọi quyền.
	SourceOwn = "own"
	// SourceCommissioned: thuê thiết kế (quyền theo hợp đồng).
	SourceCommissioned = "commissioned"
	// SourceLicensed: mua giấy phép.
	SourceLicensed = "licensed"
	// SourceFree: file miễn phí trên nền tảng khác; miễn phí không đồng nghĩa có đủ quyền.
	SourceFree = "free"
)

// Loại giấy phép bán kèm file cho người mua (giá trị cột file_sale_license.kind).
const (
	// LicensePersonal: người mua chỉ in dùng riêng.
	LicensePersonal = "personal"
	// LicenseCommercial: người mua được in ra bán.
	LicenseCommercial = "commercial"
)

// DigitalFileAggregateType là AggregateType của mọi event của DigitalFile.
const DigitalFileAggregateType = "DigitalFile"

var (
	sourceKinds  = []string{SourceOwn, SourceCommissioned, SourceLicensed, SourceFree}
	licenseKinds = []string{LicensePersonal, LicenseCommercial}
)

// FileVersion là một phiên bản bất biến của file số: nội dung là object files/{UploadID} đã đạt kiểm ở bucket catalog-files.
type FileVersion struct {
	Number    int32     `json:"number"`
	UploadID  string    `json:"uploadId"`
	Sha256    string    `json:"sha256"`
	Size      int64     `json:"size"`
	Kind      string    `json:"kind"`
	FileName  string    `json:"fileName"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
}

// FileSource là hồ sơ nguồn của file kèm ba quyền tách riêng (bảng file_source). Chuỗi rỗng = không có; ValidUntil nil = vô
// thời hạn (còn hiệu lực hết ngày đó); EvidenceUploadID là upload evidence lưu bằng chứng giấy phép tại thời điểm nhận.
type FileSource struct {
	Kind                   string     `json:"kind"`
	Owner                  string     `json:"owner,omitempty"`
	SourceURL              string     `json:"sourceUrl,omitempty"`
	License                string     `json:"license,omitempty"`
	EvidenceUploadID       string     `json:"evidenceUploadId,omitempty"`
	ValidUntil             *time.Time `json:"validUntil,omitempty"`
	Scope                  string     `json:"scope,omitempty"`
	Attribution            string     `json:"attribution,omitempty"`
	PrintForSale           bool       `json:"printForSale"`
	DistributeFile         bool       `json:"distributeFile"`
	GrantBuyerPrintForSale bool       `json:"grantBuyerPrintForSale"`
	ShareAlike             bool       `json:"shareAlike"`
}

// ThirdParty báo nguồn không phải tự thiết kế.
func (source FileSource) ThirdParty() bool { return source.Kind != SourceOwn }

// grants: tự thiết kế thì có mọi quyền, bên thứ ba chỉ có quyền được khai.
func (source FileSource) grants(right bool) bool { return !source.ThirdParty() || right }

// SaleLicense là giấy phép bán kèm file cho người mua (bảng file_sale_license).
type SaleLicense struct {
	Kind                 string `json:"kind"`
	ForbidRedistribution bool   `json:"forbidRedistribution"`
	IncludeAttribution   bool   `json:"includeAttribution"`
}

// DigitalFile là file số (BRD §4.2, spec §7.1): đối tượng độc lập liên kết sản phẩm/biến thể, bảng digital_file; phiên bản
// ở file_version chỉ ghi thêm (bản mới không ghi đè bản cũ); hồ sơ nguồn ở file_source, giấy phép bán ở file_sale_license.
type DigitalFile struct {
	id        string
	productID string
	variantID string
	name      string
	createdAt time.Time
	version   int64
	versions  []FileVersion
	source    *FileSource
	license   *SaleLicense
	events
}

// DigitalFilePayload là payload audit của DigitalFileCreated/DigitalFileVersionAdded.
type DigitalFilePayload struct {
	FileID    string `json:"fileId"`
	ProductID string `json:"productId,omitempty"`
	VariantID string `json:"variantId,omitempty"`
	Name      string `json:"name,omitempty"`
	Number    int32  `json:"number"`
	UploadID  string `json:"uploadId"`
	Sha256    string `json:"sha256"`
}

// DigitalFileRightsPayload là payload audit của DigitalFileRightsChanged.
type DigitalFileRightsPayload struct {
	FileID  string       `json:"fileId"`
	Source  FileSource   `json:"source"`
	License *SaleLicense `json:"license"`
}

// NewDigitalFile tạo file số id (UUIDv7 do app sinh) của sản phẩm productID (biến thể variantID, rỗng = cả sản phẩm; app
// đã kiểm thuộc sản phẩm) với phiên bản 1 từ upload, ghi nhận DigitalFileCreated. name trim 1..DigitalFileNameMaxLength.
// Lỗi: ErrDigitalFileNameInvalid; ErrDigitalFileUploadNotReady (upload không phải file in đã đạt kiểm).
func NewDigitalFile(id, productID, variantID, name string, upload *FileUpload, createdBy string, now time.Time) (*DigitalFile, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > DigitalFileNameMaxLength {
		return nil, ErrDigitalFileNameInvalid
	}
	if upload == nil || !upload.ReadyFor(UploadPurposePrintFile) {
		return nil, ErrDigitalFileUploadNotReady
	}
	file := &DigitalFile{id: id, productID: productID, variantID: variantID, name: name, createdAt: now,
		versions: []FileVersion{newFileVersion(1, upload, createdBy, now)}}
	file.record("DigitalFileCreated", DigitalFileAggregateType, id, DigitalFilePayload{FileID: id, ProductID: productID, VariantID: variantID, Name: name,
		Number: 1, UploadID: upload.ID(), Sha256: upload.Sha256()})
	return file, nil
}

// RestoreDigitalFile dựng lại file số đã lưu (versions theo số tăng dần); chỉ repository ở tầng store dùng.
func RestoreDigitalFile(id, productID, variantID, name string, createdAt time.Time, version int64, versions []FileVersion, source *FileSource,
	license *SaleLicense) *DigitalFile {
	return &DigitalFile{id: id, productID: productID, variantID: variantID, name: name, createdAt: createdAt, version: version, versions: versions,
		source: source, license: license}
}

func newFileVersion(number int32, upload *FileUpload, createdBy string, now time.Time) FileVersion {
	return FileVersion{Number: number, UploadID: upload.ID(), Sha256: upload.Sha256(), Size: upload.DeclaredSize(), Kind: upload.Kind(),
		FileName: upload.FileName(), CreatedBy: createdBy, CreatedAt: now}
}

// AddVersion thêm phiên bản mới (số = mới nhất + 1) từ upload, bản cũ giữ nguyên, ghi nhận DigitalFileVersionAdded; trả số
// phiên bản mới. Lỗi: ErrDigitalFileUploadNotReady; ErrDigitalFileUploadAlreadyUsed (upload đã là một phiên bản của file).
func (file *DigitalFile) AddVersion(upload *FileUpload, createdBy string, now time.Time) (int32, error) {
	if upload == nil || !upload.ReadyFor(UploadPurposePrintFile) {
		return 0, ErrDigitalFileUploadNotReady
	}
	if slices.ContainsFunc(file.versions, func(version FileVersion) bool { return version.UploadID == upload.ID() }) {
		return 0, ErrDigitalFileUploadAlreadyUsed
	}
	version := newFileVersion(file.versions[len(file.versions)-1].Number+1, upload, createdBy, now)
	file.versions = append(file.versions, version)
	file.record("DigitalFileVersionAdded", DigitalFileAggregateType, file.id, DigitalFilePayload{FileID: file.id, Number: version.Number,
		UploadID: upload.ID(), Sha256: version.Sha256})
	return version.Number, nil
}

// SetRights thay hồ sơ nguồn và giấy phép bán kèm file (license nil = không bán/phân phối file), ghi nhận
// DigitalFileRightsChanged. Chữ được trim, rỗng = không có. App đã kiểm EvidenceUploadID là tệp căn cứ đạt kiểm.
// Giấy phép không rộng hơn nguồn: bán file cần quyền phân phối, thương mại cần quyền cấp in-bán, bỏ cấm chia sẻ chỉ khi tự thiết
// kế hoặc nguồn chia sẻ tương tự; không hẹp hơn trái phép: giữ ghi công nguồn yêu cầu, không cấm chia sẻ khi nguồn chia sẻ tương
// tự. Thiếu bằng chứng/quyền in để bán vẫn lưu được nhưng chặn xuất bản (PublishBlocked).
// Lỗi: ErrFileSourceInvalid, ErrLicenseBroaderThanSource, ErrLicenseNarrowerThanSource.
func (file *DigitalFile) SetRights(source FileSource, license *SaleLicense) error {
	clean, ok := cleanFileSource(source)
	if !ok || (license != nil && !slices.Contains(licenseKinds, license.Kind)) {
		return ErrFileSourceInvalid
	}
	if license != nil {
		if !clean.grants(clean.DistributeFile) || (license.Kind == LicenseCommercial && !clean.grants(clean.GrantBuyerPrintForSale)) ||
			(!license.ForbidRedistribution && clean.ThirdParty() && !clean.ShareAlike) {
			return ErrLicenseBroaderThanSource
		}
		if clean.ThirdParty() && ((clean.ShareAlike && license.ForbidRedistribution) || (clean.Attribution != "" && !license.IncludeAttribution)) {
			return ErrLicenseNarrowerThanSource
		}
	}
	file.source, file.license = &clean, copyOf(license)
	file.record("DigitalFileRightsChanged", DigitalFileAggregateType, file.id, DigitalFileRightsPayload{FileID: file.id, Source: clean, License: license})
	return nil
}

func cleanFileSource(source FileSource) (FileSource, bool) {
	clean := source
	for _, field := range []*string{&clean.Owner, &clean.SourceURL, &clean.License, &clean.Scope, &clean.Attribution} {
		*field = strings.TrimSpace(*field)
		if utf8.RuneCountInString(*field) > FileSourceTextMaxLength {
			return FileSource{}, false
		}
	}
	if !slices.Contains(sourceKinds, clean.Kind) || (clean.ThirdParty() && (clean.Owner == "" || clean.License == "")) {
		return FileSource{}, false
	}
	if clean.SourceURL != "" {
		parsed, err := url.Parse(clean.SourceURL)
		if err != nil || !parsed.IsAbs() || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return FileSource{}, false
		}
	}
	return clean, true
}

// PublishBlocked báo file chưa đủ hồ sơ/quyền để sản phẩm dùng nó được xuất bản tính tới ngày today: chưa khai nguồn, hoặc nguồn
// bên thứ ba thiếu bằng chứng, thiếu quyền in để bán, đã hết hạn, hay có giấy phép bán mà thiếu quyền phân phối.
func (file *DigitalFile) PublishBlocked(today time.Time) bool {
	source := file.source
	if source == nil {
		return true
	}
	if !source.ThirdParty() {
		return false
	}
	expired := source.ValidUntil != nil && dateOf(*source.ValidUntil).Before(dateOf(today))
	return source.EvidenceUploadID == "" || !source.PrintForSale || expired || (file.license != nil && !source.DistributeFile)
}

// dateOf cắt t về đầu ngày theo UTC.
func dateOf(t time.Time) time.Time {
	year, month, day := t.UTC().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// ID trả định danh.
func (file *DigitalFile) ID() string { return file.id }

// ProductID trả sản phẩm liên kết.
func (file *DigitalFile) ProductID() string { return file.productID }

// VariantID trả biến thể liên kết (rỗng = cả sản phẩm).
func (file *DigitalFile) VariantID() string { return file.variantID }

// Name trả tên hiển thị trong quản trị.
func (file *DigitalFile) Name() string { return file.name }

// CreatedAt trả lúc tạo.
func (file *DigitalFile) CreatedAt() time.Time { return file.createdAt }

// Version trả phiên bản đã lưu (optimistic concurrency).
func (file *DigitalFile) Version() int64 { return file.version }

// Versions trả các phiên bản theo số tăng dần (bản sao).
func (file *DigitalFile) Versions() []FileVersion { return slices.Clone(file.versions) }

// Source trả bản sao hồ sơ nguồn (nil = chưa khai).
func (file *DigitalFile) Source() *FileSource { return copyOf(file.source) }

// License trả bản sao giấy phép bán kèm file (nil = không bán file).
func (file *DigitalFile) License() *SaleLicense { return copyOf(file.license) }

func copyOf[Value any](value *Value) *Value {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}
