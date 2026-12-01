package domain

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

var fileNow = time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)

func newPrintUpload(t *testing.T, id string) *FileUpload {
	t.Helper()
	upload, err := NewFileUpload(id, UploadPurposePrintFile, "den.stl", "model/stl", 1000, "staff-1", fileNow)
	if err != nil {
		t.Fatal(err)
	}
	return upload
}

// readyUpload trả upload mục đích purpose đã đạt kiểm với SHA-256 lặp ký tự sha.
func readyUpload(t *testing.T, id, purpose string, sha byte) *FileUpload {
	t.Helper()
	contentType := "model/stl"
	if purpose == UploadPurposeEvidence {
		contentType = "application/pdf"
	}
	upload, err := NewFileUpload(id, purpose, "den.stl", contentType, 1000, "staff-1", fileNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := upload.Complete(fileNow); err != nil {
		t.Fatal(err)
	}
	upload.RecordInspection("", 1000, strings.Repeat(string(sha), 64), fileNow)
	return upload
}

func TestTaoUploadKiemTenLoaiVaDungLuong(t *testing.T) {
	type testCase struct {
		name, purpose, fileName, contentType string
		size                                 int64
		want                                 error
	}
	for _, testCase := range []testCase{
		{"tên rỗng", UploadPurposePrintFile, "", "model/stl", 10, ErrUploadFileNameInvalid},
		{"tên có đường dẫn", UploadPurposePrintFile, "../x.stl", "model/stl", 10, ErrUploadFileNameInvalid},
		{"tên có ký tự điều khiển", UploadPurposePrintFile, "a\nb.stl", "model/stl", 10, ErrUploadFileNameInvalid},
		{"loại không hỗ trợ", UploadPurposePrintFile, "x.exe", "application/x-msdownload", 10, ErrUploadTypeNotAllowed},
		{"ảnh không phải file in", UploadPurposePrintFile, "x.png", "image/png", 10, ErrUploadTypeNotAllowed},
		{"file in không phải tệp căn cứ", UploadPurposeEvidence, "x.stl", "model/stl", 10, ErrUploadTypeNotAllowed},
		{"mục đích lạ", "avatar", "x.png", "image/png", 10, ErrUploadPurposeInvalid},
		{"dung lượng 0", UploadPurposePrintFile, "x.stl", "model/stl", 0, ErrUploadSizeInvalid},
		{"quá 100 MiB", UploadPurposePrintFile, "x.stl", "model/stl", UploadMaxBytes + 1, ErrUploadSizeInvalid},
		{"tệp căn cứ PDF", UploadPurposeEvidence, "kq.pdf", "application/pdf", 10, nil},
		{"Content-Type không phân hoa thường", UploadPurposePrintFile, "x.stl", "Model/STL", UploadMaxBytes, nil},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := NewFileUpload("u-1", testCase.purpose, testCase.fileName, testCase.contentType, testCase.size, "staff-1", fileNow)
			if !errors.Is(err, testCase.want) {
				t.Fatalf("lỗi %v, muốn %v", err, testCase.want)
			}
		})
	}
}

func TestUploadMoiChoTaiKeySuyTuID(t *testing.T) {
	upload := newPrintUpload(t, "u-1")
	if upload.Status() != UploadPending || upload.QuarantineKey() != "quarantine/u-1" || upload.ReadyKey() != "files/u-1" || upload.ContentType() != "model/stl" {
		t.Fatalf("upload mới: %s %s %s", upload.Status(), upload.QuarantineKey(), upload.ReadyKey())
	}
}

func TestBaoXongMotLanVaKetQuaKiem(t *testing.T) {
	upload := newPrintUpload(t, "u-1")
	if changed, err := upload.Complete(fileNow); !changed || err != nil {
		t.Fatalf("báo xong lần đầu: %v %v", changed, err)
	}
	if changed, err := upload.Complete(fileNow); changed || err != nil {
		t.Fatalf("báo xong lần hai: %v %v", changed, err)
	}
	if events := upload.PullEvents(); len(events) != 1 || events[0].Action != "FileUploadCompleted" {
		t.Fatalf("event: %+v", events)
	}
	if !upload.RecordInspection("", 1000, strings.Repeat("a", 64), fileNow) || upload.Status() != UploadReady || !upload.ReadyFor(UploadPurposePrintFile) {
		t.Fatalf("đạt: %s", upload.Status())
	}
	if upload.RecordInspection(RejectInfected, 0, "", fileNow) {
		t.Fatal("ghi kết quả lần hai")
	}
	if _, err := upload.Complete(fileNow); !errors.Is(err, ErrUploadAlreadyInspected) {
		t.Fatalf("báo xong sau khi kiểm: %v", err)
	}

	rejected := newPrintUpload(t, "u-2")
	if rejected.RecordInspection(RejectInfected, 0, "", fileNow) {
		t.Fatal("kiểm khi chưa báo xong")
	}
	_, _ = rejected.Complete(fileNow)
	if !rejected.RecordInspection(RejectInfected, 0, "", fileNow) || rejected.Status() != UploadRejected || rejected.RejectReason() != RejectInfected {
		t.Fatalf("từ chối: %s %s", rejected.Status(), rejected.RejectReason())
	}
	if events := rejected.PullEvents(); events[len(events)-1].Action != "FileUploadRejected" {
		t.Fatalf("event: %+v", events)
	}
}

func TestNhanDangDinhDangThat(t *testing.T) {
	binarySTL := make([]byte, 84+50*2)
	copy(binarySTL, "solid but binary")
	binary.LittleEndian.PutUint32(binarySTL[80:], 2)
	type testCase struct {
		name    string
		content []byte
		want    string
	}
	for _, testCase := range []testCase{
		{"png", []byte("\x89PNG\r\n\x1a\nxxxx"), "png"},
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, "jpeg"},
		{"pdf", []byte("%PDF-1.7"), "pdf"},
		{"3mf", []byte("PK\x03\x04rest"), "3mf"},
		{"step", []byte("ISO-10303-21;\nHEADER;"), "step"},
		{"stl nhị phân", binarySTL, "stl"},
		{"stl ascii", []byte("  solid lamp\nfacet"), "stl"},
		{"exe đổi đuôi", []byte("MZ this is an exe"), ""},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := DetectKind(testCase.content, int64(len(testCase.content))); got != testCase.want {
				t.Fatalf("DetectKind = %q, muốn %q", got, testCase.want)
			}
		})
	}
}

func TestFileSoPhienBanBatBien(t *testing.T) {
	t.Run("ac242_2 mỗi phiên bản giữ SHA-256 riêng; phiên bản mới không ghi đè bản cũ", func(t *testing.T) {
		file, err := NewDigitalFile("f-1", "p-1", "", "Đèn ngủ", readyUpload(t, "u-1", UploadPurposePrintFile, 'a'), "staff-1", fileNow)
		if err != nil {
			t.Fatal(err)
		}
		number, err := file.AddVersion(readyUpload(t, "u-2", UploadPurposePrintFile, 'b'), "staff-2", fileNow.AddDate(0, 0, 1))
		if err != nil || number != 2 {
			t.Fatalf("thêm phiên bản: %d %v", number, err)
		}
		versions := file.Versions()
		if len(versions) != 2 || versions[0].Sha256 != strings.Repeat("a", 64) || versions[0].CreatedBy != "staff-1" || !versions[0].CreatedAt.Equal(fileNow) ||
			versions[1].Sha256 != strings.Repeat("b", 64) {
			t.Fatalf("phiên bản: %+v", versions)
		}
		if events := file.PullEvents(); events[len(events)-1].Action != "DigitalFileVersionAdded" {
			t.Fatalf("event: %+v", events)
		}
	})

	t.Run("phiên bản chỉ nhận upload file in đã đạt kiểm và chưa dùng; tên 1..200 ký tự", func(t *testing.T) {
		if _, err := NewDigitalFile("f", "p", "", "x", newPrintUpload(t, "u-1"), "s", fileNow); !errors.Is(err, ErrDigitalFileUploadNotReady) {
			t.Fatalf("chưa đạt: %v", err)
		}
		if _, err := NewDigitalFile("f", "p", "", "x", readyUpload(t, "u-1", UploadPurposeEvidence, 'a'), "s", fileNow); !errors.Is(err, ErrDigitalFileUploadNotReady) {
			t.Fatalf("tệp căn cứ: %v", err)
		}
		if _, err := NewDigitalFile("f", "p", "", " ", readyUpload(t, "u-1", UploadPurposePrintFile, 'a'), "s", fileNow); !errors.Is(err, ErrDigitalFileNameInvalid) {
			t.Fatalf("tên trống: %v", err)
		}
		first := readyUpload(t, "u-1", UploadPurposePrintFile, 'a')
		file, _ := NewDigitalFile("f", "p", "", "x", first, "s", fileNow)
		if _, err := file.AddVersion(first, "s", fileNow); !errors.Is(err, ErrDigitalFileUploadAlreadyUsed) || len(file.Versions()) != 1 {
			t.Fatalf("upload đã dùng: %v", err)
		}
	})
}

func licensed(evidence string) FileSource {
	return FileSource{Kind: SourceLicensed, Owner: "Tác giả A", SourceURL: "https://example.com/model/1", License: "Thương mại có giới hạn",
		EvidenceUploadID: evidence, Scope: "Bán bản in", PrintForSale: true, DistributeFile: true}
}

func TestHoSoNguonVaGiayPhepBan(t *testing.T) {
	newFile := func(t *testing.T) *DigitalFile {
		file, err := NewDigitalFile("f-1", "p-1", "", "Đèn ngủ", readyUpload(t, "u-1", UploadPurposePrintFile, 'a'), "staff-1", fileNow)
		if err != nil {
			t.Fatal(err)
		}
		return file
	}
	today := fileNow
	yesterday := today.AddDate(0, 0, -1)
	personal := &SaleLicense{Kind: LicensePersonal, ForbidRedistribution: true}

	t.Run("ac242_3 nguồn bên thứ ba thiếu hồ sơ, bằng chứng, quyền in để bán hoặc hết hạn thì chặn xuất bản; tự thiết kế không cần", func(t *testing.T) {
		file := newFile(t)
		if !file.PublishBlocked(today) {
			t.Fatal("chưa khai nguồn vẫn xuất bản được")
		}
		if err := file.SetRights(FileSource{Kind: SourceOwn}, nil); err != nil || file.PublishBlocked(today) {
			t.Fatalf("tự thiết kế: %v", err)
		}
		noEvidence, noPrint, expired, free := licensed(""), licensed("e-1"), licensed("e-1"), licensed("e-1")
		noPrint.PrintForSale = false
		expired.ValidUntil = &yesterday
		free.Kind, free.PrintForSale = SourceFree, false
		for _, weak := range []FileSource{noEvidence, noPrint, expired, free} {
			if err := file.SetRights(weak, nil); err != nil || !file.PublishBlocked(today) {
				t.Fatalf("nguồn thiếu %+v: %v", weak, err)
			}
		}
		lastDay := licensed("e-1")
		lastDay.ValidUntil = &today
		if err := file.SetRights(lastDay, personal); err != nil || file.PublishBlocked(today.Add(15*time.Hour)) {
			t.Fatalf("còn hạn hết ngày: %v", err)
		}
		if events := file.PullEvents(); events[len(events)-1].Action != "DigitalFileRightsChanged" {
			t.Fatalf("event: %+v", events)
		}
	})

	t.Run("ac242_5 giấy phép bán kèm file không rộng hơn nguồn và không hẹp hơn trái phép", func(t *testing.T) {
		file := newFile(t)
		commercial := &SaleLicense{Kind: LicenseCommercial, ForbidRedistribution: true}
		shareable := &SaleLicense{Kind: LicensePersonal}
		noDistribute, attribution, shareAlike, grant := licensed("e"), licensed("e"), licensed("e"), licensed("e")
		noDistribute.DistributeFile = false
		attribution.Attribution = "Tác giả A, CC BY"
		shareAlike.ShareAlike = true
		grant.GrantBuyerPrintForSale = true
		type testCase struct {
			name    string
			source  FileSource
			license *SaleLicense
			want    error
		}
		for _, testCase := range []testCase{
			{"bán file khi nguồn không cho phân phối", noDistribute, personal, ErrLicenseBroaderThanSource},
			{"cho người mua in bán khi nguồn không cấp", licensed("e"), commercial, ErrLicenseBroaderThanSource},
			{"cho người mua chia sẻ file", licensed("e"), shareable, ErrLicenseBroaderThanSource},
			{"bỏ ghi công nguồn yêu cầu", attribution, personal, ErrLicenseNarrowerThanSource},
			{"cấm chia sẻ khi nguồn chia sẻ tương tự", shareAlike, personal, ErrLicenseNarrowerThanSource},
		} {
			if err := file.SetRights(testCase.source, testCase.license); !errors.Is(err, testCase.want) {
				t.Errorf("%s: %v", testCase.name, err)
			}
		}
		if file.Source() != nil {
			t.Fatal("ghi lọt hồ sơ sai")
		}
		shareAlikeAttribution := licensed("e")
		shareAlikeAttribution.ShareAlike, shareAlikeAttribution.Attribution = true, "Tác giả A, CC BY-SA"
		for _, valid := range []struct {
			source  FileSource
			license *SaleLicense
		}{
			{grant, commercial},
			{shareAlikeAttribution, &SaleLicense{Kind: LicensePersonal, IncludeAttribution: true}},
			{noDistribute, nil},
			{FileSource{Kind: SourceOwn}, &SaleLicense{Kind: LicenseCommercial}},
		} {
			if err := file.SetRights(valid.source, valid.license); err != nil {
				t.Errorf("hợp lệ %+v: %v", valid, err)
			}
		}
	})

	t.Run("hồ sơ nguồn bên thứ ba cần chủ sở hữu và giấy phép; loại, URL phải hợp lệ", func(t *testing.T) {
		file := newFile(t)
		blankOwner, noLicense, badKind, script, longScope := licensed("e"), licensed("e"), licensed("e"), licensed("e"), licensed("e")
		blankOwner.Owner = " "
		noLicense.License = ""
		badKind.Kind = "stolen"
		script.SourceURL = "javascript:alert(1)"
		longScope.Scope = strings.Repeat("x", FileSourceTextMaxLength+1)
		for _, source := range []FileSource{blankOwner, noLicense, badKind, script, longScope} {
			if err := file.SetRights(source, nil); !errors.Is(err, ErrFileSourceInvalid) {
				t.Errorf("%+v: %v", source, err)
			}
		}
		if err := file.SetRights(licensed("e"), &SaleLicense{Kind: "vip"}); !errors.Is(err, ErrFileSourceInvalid) {
			t.Errorf("giấy phép lạ: %v", err)
		}
	})
}

func TestBoMediaSanPham(t *testing.T) {
	alt := func(texts ...string) []LocalizedText {
		result := []LocalizedText{{Locale: "vi", Text: texts[0]}}
		if len(texts) > 1 {
			result = append(result, LocalizedText{Locale: "en", Text: texts[1]})
		}
		return result
	}

	t.Run("ảnh công khai giữ thứ tự mảng, tham chiếu id media của content, alt theo locale", func(t *testing.T) {
		gallery := NewProductGallery("p-1")
		if err := gallery.SetMedia([]ProductMedia{{MediaID: "a", Alt: alt("Đèn ngủ", "Night lamp")}, {MediaID: "b", VariantID: "v-1", Alt: alt("Bản đen")}},
			[]string{"v-1"}); err != nil {
			t.Fatal(err)
		}
		media := gallery.Media()
		if len(media) != 2 || media[0].MediaID != "a" || media[1].VariantID != "v-1" || media[0].Alt[1].Locale != "en" {
			t.Fatalf("media: %+v", media)
		}
		events := gallery.PullEvents()
		if payload := events[0].Payload.(ProductMediaPayload); !slices.Equal(payload.MediaIDs, []string{"a", "b"}) {
			t.Fatalf("event: %+v", payload)
		}
	})

	t.Run("ảnh thiếu id, alt sai, biến thể lạ hoặc quá nhiều ảnh bị từ chối, không đổi bộ cũ", func(t *testing.T) {
		gallery := NewProductGallery("p-1")
		_ = gallery.SetMedia([]ProductMedia{{MediaID: "keep", Alt: alt("x")}}, nil)
		tooMany := make([]ProductMedia, GalleryMaxItems+1)
		for i := range tooMany {
			tooMany[i] = ProductMedia{MediaID: "keep", Alt: alt("x")}
		}
		for _, items := range [][]ProductMedia{
			{{Alt: alt("x")}},
			{{MediaID: "keep"}},
			{{MediaID: "keep", Alt: []LocalizedText{{Locale: "en", Text: "Lamp"}}}},
			{{MediaID: "keep", Alt: []LocalizedText{{Locale: "VI!", Text: "x"}}}},
			{{MediaID: "keep", Alt: alt(strings.Repeat("x", MediaAltMaxLength+1))}},
			tooMany,
		} {
			if err := gallery.SetMedia(items, nil); !errors.Is(err, ErrProductMediaInvalid) {
				t.Errorf("%d mục: %v", len(items), err)
			}
		}
		if err := gallery.SetMedia([]ProductMedia{{MediaID: "keep", VariantID: "v-x", Alt: alt("x")}}, nil); !errors.Is(err, ErrProductMediaVariantNotInProduct) {
			t.Errorf("biến thể lạ: %v", err)
		}
		if media := gallery.Media(); len(media) != 1 || media[0].MediaID != "keep" {
			t.Fatalf("bộ cũ bị đổi: %+v", media)
		}
	})

	t.Run("ac243_3 asset xem trước luôn là preview/{sha256}.glb ở catalog-preview, không bao giờ trỏ tới file in", func(t *testing.T) {
		gallery := NewProductGallery("p-1")
		hash := strings.Repeat("a", 64)
		if err := gallery.SetPreviews([]ProductPreview{{Sha256: hash}}, nil); err != nil {
			t.Fatal(err)
		}
		if PreviewBucket != "catalog-preview" || PreviewKey(gallery.Previews()[0].Sha256) != "preview/"+hash+".glb" {
			t.Fatalf("key: %s", PreviewKey(hash))
		}
		for _, bad := range []string{"files/u-1", "quarantine/u-1", "../" + hash, strings.ToUpper(hash), hash[:63], hash + "\n", "", " "} {
			if err := gallery.SetPreviews([]ProductPreview{{Sha256: bad}}, nil); !errors.Is(err, ErrProductPreviewInvalid) {
				t.Errorf("%q: %v", bad, err)
			}
		}
		if err := gallery.SetPreviews([]ProductPreview{{Sha256: hash, VariantID: "v-x"}}, nil); !errors.Is(err, ErrProductMediaVariantNotInProduct) {
			t.Errorf("biến thể lạ: %v", err)
		}
		if previews := gallery.Previews(); len(previews) != 1 || previews[0].Sha256 != hash {
			t.Fatalf("bộ cũ bị đổi: %+v", previews)
		}
	})
}
