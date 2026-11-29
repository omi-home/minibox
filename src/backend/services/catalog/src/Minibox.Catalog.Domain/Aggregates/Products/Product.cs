using System.Globalization;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Domain.Aggregates.ProductTypes;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Domain.Aggregates.Products;

/// <summary>Trạng thái của <see cref="Product"/> (giá trị cột <c>product.status</c>, BRD BR-CAT-05).</summary>
public static class ProductStatuses
{
    /// <summary>Nháp: đang soạn, chưa gửi duyệt.</summary>
    public const string Draft = "draft";

    /// <summary>Đã gửi, chờ duyệt.</summary>
    public const string InReview = "in_review";

    /// <summary>Đang bán (hiện ở shop).</summary>
    public const string Published = "published";

    /// <summary>Bị từ chối, sửa rồi gửi lại.</summary>
    public const string Rejected = "rejected";

    /// <summary>Tạm dừng bán.</summary>
    public const string Paused = "paused";

    /// <summary>Lưu trữ, không dùng nữa (trạng thái cuối).</summary>
    public const string Archived = "archived";
}

/// <summary>Hành động chuyển trạng thái của <see cref="Product.Transition"/>.</summary>
public static class ProductActions
{
    /// <summary>Gửi duyệt (draft/rejected → in_review); quyền <c>catalog.product.submit</c>.</summary>
    public const string Submit = "submit";

    /// <summary>Duyệt (in_review → published); người duyệt khác người gửi.</summary>
    public const string Approve = "approve";

    /// <summary>Từ chối (in_review → rejected), bắt buộc lý do; người duyệt khác người gửi.</summary>
    public const string Reject = "reject";

    /// <summary>Tạm dừng (published → paused), bắt buộc lý do.</summary>
    public const string Pause = "pause";

    /// <summary>Mở bán lại (paused → published).</summary>
    public const string Resume = "resume";

    /// <summary>Lưu trữ (mọi trạng thái trừ in_review/archived → archived).</summary>
    public const string Archive = "archive";

    /// <summary>Hành động của người duyệt (quyền <c>catalog.product.approve</c>).</summary>
    public static readonly IReadOnlyList<string> Review = [Approve, Reject, Pause, Resume, Archive];
}

/// <summary>Chế độ theo dõi tồn của biến thể (giá trị cột <c>product_variant.tracking_mode</c>, BRD BR-CAT-04).</summary>
public static class TrackingModes
{
    /// <summary>Chỉ theo SKU (số lượng).</summary>
    public const string Sku = "sku";

    /// <summary>Theo lô.</summary>
    public const string Lot = "lot";

    /// <summary>Theo từng serial.</summary>
    public const string Serial = "serial";

    /// <summary>Mọi chế độ hợp lệ.</summary>
    public static readonly IReadOnlyList<string> All = [Sku, Lot, Serial];
}

/// <summary>Phương thức cung cấp của biến thể (giá trị cột <c>product_variant.supply_method</c>, BRD BR-CAT-03).</summary>
public static class SupplyMethods
{
    /// <summary>Chỉ bán từ tồn có sẵn.</summary>
    public const string StockOnly = "stock_only";

    /// <summary>In theo đơn, không dùng tồn.</summary>
    public const string MadeToOrder = "made_to_order";

    /// <summary>Lấy tồn có sẵn trước, phần thiếu in theo đơn.</summary>
    public const string StockThenMake = "stock_then_make";

    /// <summary>Mọi phương thức hợp lệ.</summary>
    public static readonly IReadOnlyList<string> All = [StockOnly, MadeToOrder, StockThenMake];
}

/// <summary>Cấu phần chi phí ước tính của biến thể (VND, mỗi cấu phần &gt;= 0); dữ liệu nội bộ, độc lập với giá bán (BRD §4.4).</summary>
/// <param name="Material">Vật liệu.</param>
/// <param name="Machine">Máy.</param>
/// <param name="Labor">Nhân công.</param>
/// <param name="Parts">Linh kiện.</param>
/// <param name="PostProcessing">Hậu xử lý.</param>
/// <param name="Waste">Hao hụt.</param>
/// <param name="Packaging">Đóng gói.</param>
public sealed record CostEstimate(long Material, long Machine, long Labor, long Parts, long PostProcessing, long Waste, long Packaging)
{
    /// <summary>Tổng ước tính.</summary>
    public long Total => Material + Machine + Labor + Parts + PostProcessing + Waste + Packaging;

    internal bool IsValid => new[] { Material, Machine, Labor, Parts, PostProcessing, Waste, Packaging }.All(x => x is >= 0 and <= Product.MaxPrice);
}

/// <summary>Giá trị chọn cho một thuộc tính tạo biến thể (đầu vào của <see cref="Product.AddVariant"/>).</summary>
/// <param name="Code">Mã thuộc tính tạo biến thể của nhóm.</param>
/// <param name="Value">Mã giá trị cho phép.</param>
public sealed record VariantOptionInput(string Code, string Value);

/// <summary>Dữ liệu riêng sửa được của biến thể (đầu vào của <see cref="Product.AddVariant"/>/<see cref="Product.UpdateVariant"/>).</summary>
/// <param name="TrackingMode">Chế độ theo dõi (<see cref="TrackingModes"/>).</param>
/// <param name="SupplyMethod">Phương thức cung cấp (<see cref="SupplyMethods"/>), bắt buộc.</param>
/// <param name="WeightGrams">Khối lượng (gram, &gt; 0); <c>null</c> = chưa có.</param>
/// <param name="LengthMm">Dài (mm, &gt; 0); <c>null</c> = chưa có.</param>
/// <param name="WidthMm">Rộng (mm, &gt; 0); <c>null</c> = chưa có.</param>
/// <param name="HeightMm">Cao (mm, &gt; 0); <c>null</c> = chưa có.</param>
/// <param name="Images">Khoá object ảnh trong bucket <c>catalog-files</c> theo thứ tự hiển thị.</param>
public sealed record VariantData(string TrackingMode, string SupplyMethod, int? WeightGrams, int? LengthMm, int? WidthMm, int? HeightMm, IReadOnlyList<string> Images);

/// <summary>Nội dung dịch của sản phẩm ở một locale (đầu vào của <see cref="Product.Create"/>/<see cref="Product.Update"/>).</summary>
/// <param name="Locale">Mã BCP 47.</param>
/// <param name="Name">Tên hiển thị.</param>
/// <param name="Description">Mô tả; <c>null</c> = không có.</param>
/// <param name="Slug">Đoạn URL theo ngôn ngữ.</param>
/// <param name="SeoTitle">Tiêu đề SEO; <c>null</c> = dùng tên.</param>
/// <param name="SeoDescription">Mô tả SEO; <c>null</c> = không có.</param>
public sealed record ProductText(string Locale, string Name, string? Description, string Slug, string? SeoTitle, string? SeoDescription);

/// <summary>Giá trị của một thuộc tính mô tả (đầu vào của <see cref="Product"/>).</summary>
/// <param name="Code">Mã thuộc tính trong nhóm của sản phẩm.</param>
/// <param name="Values">Giá trị: một phần tử, trừ <c>multi_select</c> (một hoặc nhiều mã cho phép).</param>
public sealed record AttributeValueInput(string Code, IReadOnlyList<string> Values);

/// <summary>Sản phẩm (bảng <c>product</c>, BRD BR-CAT-01/02): thuộc một nhóm (<see cref="ProductType"/>) và một danh mục, nhiều bộ sưu tập/thẻ
/// (<c>product_taxon</c>); tên/mô tả/slug/SEO theo locale ở <c>product_translation</c>, slug cũ ở <c>product_slug_history</c>;
/// giá trị thuộc tính mô tả ở <c>product_attribute_value</c>.</summary>
/// <remarks>Thuộc tính tạo biến thể không đặt ở sản phẩm mà ở biến thể (<see cref="Variants"/>, bảng <c>product_variant</c>): chỉ tổ hợp người dùng chọn
/// mới thành biến thể, mỗi tổ hợp một lần, SKU duy nhất (trong sản phẩm kiểm ở đây, toàn hệ thống do repository + unique index). Giá trị chuẩn hoá: number dạng invariant bỏ số 0 thừa,
/// boolean <c>true</c>/<c>false</c>, select/multi_select là mã giá trị cho phép (mỗi mã một dòng).</remarks>
public sealed partial class Product : AggregateRoot<Guid>
{
    /// <summary>Độ dài tối đa của tên.</summary>
    public const int NameMaxLength = 200;

    /// <summary>Độ dài tối đa của mô tả.</summary>
    public const int DescriptionMaxLength = 20000;

    /// <summary>Độ dài tối đa của slug.</summary>
    public const int SlugMaxLength = 200;

    /// <summary>Độ dài tối đa của tiêu đề SEO.</summary>
    public const int SeoTitleMaxLength = 200;

    /// <summary>Độ dài tối đa của mô tả SEO.</summary>
    public const int SeoDescriptionMaxLength = 500;

    /// <summary>Độ dài tối đa của giá trị thuộc tính kiểu text.</summary>
    public const int TextValueMaxLength = 2000;

    /// <summary>Số ảnh tối đa mỗi biến thể.</summary>
    public const int MaxVariantImages = 20;

    /// <summary>Độ dài tối đa của khoá ảnh.</summary>
    public const int ImageKeyMaxLength = 500;

    /// <summary>Độ dài tối đa của lý do chuyển trạng thái.</summary>
    public const int ReasonMaxLength = 1000;

    /// <summary>Giá bán tối đa (VND).</summary>
    public const long MaxPrice = 1_000_000_000_000;

    readonly List<ProductTranslation> _translations = [];
    readonly List<ProductSlugRedirect> _slugHistory = [];
    readonly List<ProductAttributeValue> _attributeValues = [];
    readonly List<ProductTaxonLink> _taxa = [];
    readonly List<ProductVariant> _variants = [];
    readonly List<ProductStatusChange> _statusHistory = [];

    // Bảng chuyển tường minh (spec §5.4): (trạng thái hiện tại, hành động) → trạng thái mới.
    static readonly Dictionary<(string From, string Action), string> Transitions = new()
    {
        [(ProductStatuses.Draft, ProductActions.Submit)] = ProductStatuses.InReview,
        [(ProductStatuses.Rejected, ProductActions.Submit)] = ProductStatuses.InReview,
        [(ProductStatuses.InReview, ProductActions.Approve)] = ProductStatuses.Published,
        [(ProductStatuses.InReview, ProductActions.Reject)] = ProductStatuses.Rejected,
        [(ProductStatuses.Published, ProductActions.Pause)] = ProductStatuses.Paused,
        [(ProductStatuses.Paused, ProductActions.Resume)] = ProductStatuses.Published,
        [(ProductStatuses.Draft, ProductActions.Archive)] = ProductStatuses.Archived,
        [(ProductStatuses.Rejected, ProductActions.Archive)] = ProductStatuses.Archived,
        [(ProductStatuses.Published, ProductActions.Archive)] = ProductStatuses.Archived,
        [(ProductStatuses.Paused, ProductActions.Archive)] = ProductStatuses.Archived,
    };

    Product(Guid id) : base(id) { }

    /// <summary>Nhóm sản phẩm (quyết định bộ thuộc tính).</summary>
    public Guid ProductTypeId { get; private set; }

    /// <summary>Danh mục.</summary>
    public Guid CategoryId { get; private set; }

    /// <summary>Trạng thái (<see cref="ProductStatuses"/>).</summary>
    public string Status { get; private set; } = ProductStatuses.Draft;

    /// <summary>Phiên bản cho optimistic concurrency (cột <c>version</c>).</summary>
    public long Version { get; private set; }

    /// <summary>Bản dịch hiện hành; luôn có <see cref="LocaleChain.Default"/>.</summary>
    public IReadOnlyList<ProductTranslation> Translations => _translations;

    /// <summary>Slug đã thay để redirect 301 về slug hiện hành.</summary>
    public IReadOnlyList<ProductSlugRedirect> SlugHistory => _slugHistory;

    /// <summary>Giá trị thuộc tính mô tả (multi_select nhiều dòng cùng thuộc tính).</summary>
    public IReadOnlyList<ProductAttributeValue> AttributeValues => _attributeValues;

    /// <summary>Liên kết bộ sưu tập/thẻ (dòng <c>product_taxon</c>).</summary>
    public IReadOnlyList<ProductTaxonLink> Taxa => _taxa;

    /// <summary>Biến thể theo thứ tự tạo.</summary>
    public IReadOnlyList<ProductVariant> Variants => _variants;

    /// <summary>Lịch sử chuyển trạng thái theo thời gian (chỉ ghi thêm).</summary>
    public IReadOnlyList<ProductStatusChange> StatusHistory => _statusHistory;

    /// <summary>Bộ sưu tập và thẻ đang gắn.</summary>
    public IReadOnlyList<Guid> TaxonIds => _taxa.Select(t => t.TaxonId).ToArray();

    /// <summary>Tạo sản phẩm nháp; phát <see cref="ProductCreated"/>.</summary>
    /// <param name="type">Nhóm đang hoạt động (người gọi đã kiểm).</param>
    /// <param name="categoryId">Danh mục đang hoạt động (người gọi đã kiểm).</param>
    /// <param name="texts">Bản dịch, bắt buộc có <c>vi</c>.</param>
    /// <param name="values">Giá trị thuộc tính mô tả theo bộ thuộc tính của <paramref name="type"/>.</param>
    /// <param name="now">Thời điểm tạo (sinh Id UUIDv7).</param>
    /// <returns>Sản phẩm mới; lỗi <see cref="ProductErrors.TranslationInvalid"/>, <see cref="ProductErrors.DefaultTranslationMissing"/>
    /// hoặc <see cref="ProductErrors.AttributeValueInvalid"/>.</returns>
    public static Result<Product> Create(ProductType type, Guid categoryId, IReadOnlyCollection<ProductText> texts,
        IReadOnlyCollection<AttributeValueInput> values, DateTimeOffset now)
    {
        var product = new Product(Guid.CreateVersion7(now));
        var set = product.Set(type, categoryId, texts, values, now);
        if (set.IsFailure)
            return set.Error;
        product.Raise(new ProductCreated(product.Id, type.Id, categoryId, set.Value.Texts, set.Value.Values));
        return product;
    }

    /// <summary>Sửa nháp: nhóm, danh mục, toàn bộ bản dịch và giá trị thuộc tính; slug đổi hoặc locale bị bỏ thì slug cũ vào <see cref="SlugHistory"/>.
    /// Phát <see cref="ProductUpdated"/>.</summary>
    /// <param name="type">Nhóm đang hoạt động (có thể khác nhóm cũ; giá trị kiểm theo nhóm này).</param>
    /// <param name="categoryId">Danh mục đang hoạt động.</param>
    /// <param name="texts">Bộ bản dịch mới (thay hết bộ cũ).</param>
    /// <param name="values">Bộ giá trị thuộc tính mới (thay hết bộ cũ).</param>
    /// <param name="now">Thời điểm sửa.</param>
    /// <returns>Thành công; lỗi như <see cref="Create"/> hoặc <see cref="ProductErrors.ProductTypeLocked"/> (đổi nhóm khi đã có biến thể); lỗi thì không đổi gì.</returns>
    public Result Update(ProductType type, Guid categoryId, IReadOnlyCollection<ProductText> texts, IReadOnlyCollection<AttributeValueInput> values, DateTimeOffset now)
    {
        var set = Set(type, categoryId, texts, values, now);
        if (set.IsFailure)
            return set.Error;
        Raise(new ProductUpdated(Id, type.Id, categoryId, set.Value.Texts, set.Value.Values));
        return Result.Success();
    }

    /// <summary>Thay trọn bộ sưu tập/thẻ đang gắn (bỏ trùng); phát <see cref="ProductTaxaChanged"/>.</summary>
    /// <param name="taxonIds">Taxon đang hoạt động (người gọi đã kiểm).</param>
    /// <param name="now">Thời điểm.</param>
    public void SetTaxa(IReadOnlyCollection<Guid> taxonIds, DateTimeOffset now)
    {
        var ids = taxonIds.Distinct().ToArray();
        ProductType.Sync(_taxa, ids, t => t.TaxonId.ToString(), id => id.ToString(), (id, _) => new ProductTaxonLink(id), (_, _, _) => { });
        Raise(new ProductTaxaChanged(Id, ids, now));
    }

    /// <summary>Thêm biến thể cho một tổ hợp được chọn (đúng một giá trị cho mỗi thuộc tính tạo biến thể của nhóm; nhóm không có thì tổ hợp rỗng).
    /// Biến thể mới đang hoạt động; phát <see cref="ProductVariantChanged"/>.</summary>
    /// <param name="type">Nhóm hiện tại của sản phẩm.</param>
    /// <param name="sku">SKU; được trim và viết hoa.</param>
    /// <param name="options">Tổ hợp giá trị thuộc tính tạo biến thể.</param>
    /// <param name="data">Dữ liệu riêng.</param>
    /// <param name="now">Thời điểm tạo (sinh Id UUIDv7).</param>
    /// <returns>Biến thể mới; lỗi <see cref="ProductErrors.SkuInvalid"/>, <see cref="ProductErrors.SkuTaken"/> (trùng trong sản phẩm),
    /// <see cref="ProductErrors.VariantOptionsInvalid"/>, <see cref="ProductErrors.VariantDataInvalid"/> hoặc <see cref="ProductErrors.VariantCombinationTaken"/>.</returns>
    /// <exception cref="ArgumentException">Khi <paramref name="type"/> không phải nhóm của sản phẩm.</exception>
    public Result<ProductVariant> AddVariant(ProductType type, string sku, IReadOnlyCollection<VariantOptionInput> options, VariantData data, DateTimeOffset now)
    {
        if (type.Id != ProductTypeId)
            throw new ArgumentException("Nhóm không khớp sản phẩm.", nameof(type));
        var cleanSku = sku?.Trim().ToUpperInvariant();
        if (cleanSku is null || !TextRules.Sku().IsMatch(cleanSku))
            return ProductErrors.SkuInvalid;
        if (_variants.Any(v => v.Sku == cleanSku))
            return ProductErrors.SkuTaken;
        var rows = ValidateOptions(type, options);
        if (rows is null)
            return ProductErrors.VariantOptionsInvalid;
        var clean = ValidateData(data);
        if (clean is null)
            return ProductErrors.VariantDataInvalid;
        if (_variants.Any(v => v.Options.Count == rows.Length && rows.All(r => v.Options.Any(o => o.AttributeId == r.AttributeId && o.Value == r.Value))))
            return ProductErrors.VariantCombinationTaken;
        var variant = new ProductVariant(Guid.CreateVersion7(now), cleanSku, rows, clean);
        _variants.Add(variant);
        RaiseVariantChanged(variant);
        return variant;
    }

    /// <summary>Sửa dữ liệu riêng của biến thể (thay trọn); SKU và tổ hợp không đổi. Phát <see cref="ProductVariantChanged"/>.</summary>
    /// <param name="variantId">Biến thể của sản phẩm.</param>
    /// <param name="data">Dữ liệu mới.</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.VariantNotFound"/> hoặc <see cref="ProductErrors.VariantDataInvalid"/>; lỗi thì không đổi gì.</returns>
    public Result UpdateVariant(Guid variantId, VariantData data)
    {
        var variant = _variants.FirstOrDefault(v => v.Id == variantId);
        if (variant is null)
            return ProductErrors.VariantNotFound;
        var clean = ValidateData(data);
        if (clean is null)
            return ProductErrors.VariantDataInvalid;
        variant.Set(clean);
        RaiseVariantChanged(variant);
        return Result.Success();
    }

    /// <summary>Vô hiệu (không đặt mới, không hiện để chọn) hoặc kích hoạt lại biến thể; idempotent. Đổi trạng thái thì phát <see cref="ProductVariantChanged"/>.</summary>
    /// <param name="variantId">Biến thể của sản phẩm.</param>
    /// <param name="active"><c>true</c> = kích hoạt, <c>false</c> = vô hiệu.</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.VariantNotFound"/>.</returns>
    public Result SetVariantActive(Guid variantId, bool active)
    {
        var variant = _variants.FirstOrDefault(v => v.Id == variantId);
        if (variant is null)
            return ProductErrors.VariantNotFound;
        if (variant.Active == active)
            return Result.Success();
        variant.Active = active;
        RaiseVariantChanged(variant);
        return Result.Success();
    }

    /// <summary>Chuyển trạng thái xuất bản theo bảng chuyển tường minh và ghi lịch sử. Phát <see cref="ProductStatusChanged"/>.</summary>
    /// <param name="action">Hành động (<see cref="ProductActions"/>).</param>
    /// <param name="actor">Người thực hiện (<c>sub</c>).</param>
    /// <param name="reason">Lý do; bắt buộc với <see cref="ProductActions.Reject"/>/<see cref="ProductActions.Pause"/>, tối đa <see cref="ReasonMaxLength"/> ký tự.</param>
    /// <param name="now">Thời điểm (sinh Id UUIDv7 cho dòng lịch sử).</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.TransitionInvalid"/> (sai luồng), <see cref="ProductErrors.ReasonRequired"/> hoặc
    /// <see cref="SeparationOfDuties.SameActor"/> (người gửi tự duyệt/từ chối); lỗi thì không đổi gì.</returns>
    public Result Transition(string action, string actor, string? reason, DateTimeOffset now)
    {
        if (action is null || !Transitions.TryGetValue((Status, action), out var to))
            return ProductErrors.TransitionInvalid;
        reason = string.IsNullOrWhiteSpace(reason) ? null : reason.Trim();
        if (reason?.Length > ReasonMaxLength || (reason is null && action is ProductActions.Reject or ProductActions.Pause))
            return ProductErrors.ReasonRequired;
        if (action is ProductActions.Approve or ProductActions.Reject)
        {
            var submitter = _statusHistory.LastOrDefault(h => h.ToStatus == ProductStatuses.InReview)?.Actor;
            var separated = SeparationOfDuties.Ensure(submitter, actor);
            if (separated.IsFailure)
                return separated;
        }
        var from = Status;
        Status = to;
        _statusHistory.Add(new ProductStatusChange(Guid.CreateVersion7(now), from, to, actor, reason, now));
        Raise(new ProductStatusChanged(Id, from, to, actor, reason, now));
        return Result.Success();
    }

    /// <summary>Đặt giá bán (VND) của biến thể và ghi một dòng lịch sử; cùng giá thì không đổi gì. Phát <see cref="ProductVariantPriceChanged"/>.</summary>
    /// <param name="variantId">Biến thể của sản phẩm.</param>
    /// <param name="price">Giá mới, 1..<see cref="MaxPrice"/>.</param>
    /// <param name="changedBy">Người đổi (<c>sub</c>, hoặc <c>system</c>).</param>
    /// <param name="now">Thời điểm đổi (sinh Id UUIDv7 cho dòng lịch sử).</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.PriceInvalid"/> hoặc <see cref="ProductErrors.VariantNotFound"/>; lỗi thì không đổi gì.</returns>
    /// <remarks>Giá trong đơn là bản chụp lúc đặt; đổi giá chỉ tác động giỏ/báo giá tính lại sau đó.</remarks>
    public Result SetVariantPrice(Guid variantId, long price, string changedBy, DateTimeOffset now)
    {
        if (price is < 1 or > MaxPrice)
            return ProductErrors.PriceInvalid;
        var variant = _variants.FirstOrDefault(v => v.Id == variantId);
        if (variant is null)
            return ProductErrors.VariantNotFound;
        if (variant.Price == price)
            return Result.Success();
        var old = variant.Price;
        variant.SetPrice(new ProductVariantPrice(Guid.CreateVersion7(now), price, changedBy, now));
        Raise(new ProductVariantPriceChanged(Id, variant.Id, variant.Sku, old, price, changedBy, now));
        return Result.Success();
    }

    /// <summary>Thay trọn cấu phần chi phí ước tính của biến thể; không đụng giá bán. Phát <see cref="ProductVariantCostChanged"/>.</summary>
    /// <param name="variantId">Biến thể của sản phẩm.</param>
    /// <param name="cost">Cấu phần mới, mỗi cấu phần 0..<see cref="MaxPrice"/>.</param>
    /// <returns>Thành công; lỗi <see cref="ProductErrors.CostInvalid"/> hoặc <see cref="ProductErrors.VariantNotFound"/>; lỗi thì không đổi gì.</returns>
    public Result SetVariantCost(Guid variantId, CostEstimate cost)
    {
        if (cost is null || !cost.IsValid)
            return ProductErrors.CostInvalid;
        var variant = _variants.FirstOrDefault(v => v.Id == variantId);
        if (variant is null)
            return ProductErrors.VariantNotFound;
        if (variant.Cost == cost)
            return Result.Success();
        variant.Cost = cost;
        Raise(new ProductVariantCostChanged(Id, variant.Id, cost));
        return Result.Success();
    }

    void RaiseVariantChanged(ProductVariant v) => Raise(new ProductVariantChanged(Id, v.Id, v.Sku,
        v.Options.Select(o => new AttributeUsage(o.AttributeId, o.Value)).ToArray(), v.TrackingMode, v.SupplyMethod, v.Active, v.WeightGrams, v.LengthMm, v.WidthMm, v.HeightMm, v.Images));

    // Đúng một giá trị cho phép cho mỗi thuộc tính tạo biến thể, không thừa; null nếu sai.
    static ProductVariantOption[]? ValidateOptions(ProductType type, IReadOnlyCollection<VariantOptionInput>? options)
    {
        var input = (options ?? []).ToArray();
        var variantAttributes = type.Attributes.Where(a => a.Variant).ToArray();
        if (input.Length != variantAttributes.Length || input.Any(o => o is null))
            return null;
        var rows = new List<ProductVariantOption>();
        foreach (var attribute in variantAttributes)
        {
            var chosen = input.Where(o => o.Code == attribute.Code).ToArray();
            if (chosen.Length != 1 || attribute.Values.All(v => v.Code != chosen[0].Value))
                return null;
            rows.Add(new ProductVariantOption(attribute.Id, chosen[0].Value));
        }
        return rows.ToArray();
    }

    // Dữ liệu đã chuẩn hoá (ảnh trim, bỏ trùng); null nếu sai.
    static VariantData? ValidateData(VariantData? d)
    {
        if (d is null || d.TrackingMode is null || !TrackingModes.All.Contains(d.TrackingMode)
            || d.SupplyMethod is null || !SupplyMethods.All.Contains(d.SupplyMethod)
            || new[] { d.WeightGrams, d.LengthMm, d.WidthMm, d.HeightMm }.Any(x => x <= 0))
            return null;
        var images = (d.Images ?? []).Select(i => i?.Trim()).ToArray();
        if (images.Length > MaxVariantImages || images.Any(i => string.IsNullOrEmpty(i) || i.Length > ImageKeyMaxLength))
            return null;
        return d with { Images = images.Distinct().ToArray()! };
    }

    /// <summary>Liệt kê thuộc tính mô tả bắt buộc của nhóm mà sản phẩm chưa có giá trị (kiểm khi gửi duyệt).</summary>
    /// <param name="type">Nhóm hiện tại của sản phẩm.</param>
    /// <returns>Mã thuộc tính theo thứ tự trong nhóm; rỗng = đủ.</returns>
    /// <exception cref="ArgumentException">Khi <paramref name="type"/> không phải nhóm của sản phẩm.</exception>
    public IReadOnlyList<string> MissingRequiredAttributes(ProductType type)
    {
        if (type.Id != ProductTypeId)
            throw new ArgumentException("Nhóm không khớp sản phẩm.", nameof(type));
        return type.Attributes.Where(a => a.Required && !a.Variant && _attributeValues.All(v => v.AttributeId != a.Id)).Select(a => a.Code).ToArray();
    }

    /// <summary>Hành động có hợp lệ ở trạng thái hiện tại không (không xét lý do, người làm).</summary>
    /// <param name="action">Hành động.</param>
    /// <returns><c>true</c> nếu máy trạng thái cho phép.</returns>
    public bool Allows(string action) => Transitions.ContainsKey((Status, action));

    /// <summary>Các mục còn thiếu để gửi duyệt/xuất bản (BR-CAT-05), mã ổn định: <c>variant_missing</c>, <c>price_missing:{sku}</c>, <c>media_missing</c>,
    /// <c>attribute_missing:{code}</c>, <c>safety_info_missing</c>. Biến thể ngừng bán không bị xét.</summary>
    /// <param name="type">Nhóm hiện tại của sản phẩm.</param>
    /// <param name="hasMedia">Sản phẩm có ít nhất một ảnh công khai.</param>
    /// <returns>Danh sách mã; rỗng = đủ.</returns>
    public IReadOnlyList<string> SubmissionGaps(ProductType type, bool hasMedia)
    {
        var gaps = new List<string>();
        var active = _variants.Where(v => v.Active).ToList();
        if (active.Count == 0)
            gaps.Add("variant_missing");
        gaps.AddRange(active.Where(v => v.Price is null).Select(v => "price_missing:" + v.Sku));
        if (!hasMedia)
            gaps.Add("media_missing");
        gaps.AddRange(MissingRequiredAttributes(type).Select(c => "attribute_missing:" + c));
        if (MissingSafetyInfo(type))
            gaps.Add("safety_info_missing");
        return gaps;
    }

    Result<(ProductText[] Texts, AttributeValueInput[] Values)> Set(ProductType type, Guid categoryId, IReadOnlyCollection<ProductText> texts,
        IReadOnlyCollection<AttributeValueInput> values, DateTimeOffset now)
    {
        if (_variants.Count > 0 && type.Id != ProductTypeId)
            return ProductErrors.ProductTypeLocked;
        var cleanTexts = ValidateTexts(texts);
        if (cleanTexts.IsFailure)
            return cleanTexts.Error;
        var rows = ValidateValues(type, values);
        if (rows.IsFailure)
            return rows.Error;

        (ProductTypeId, CategoryId) = (type.Id, categoryId);
        var next = cleanTexts.Value.ToDictionary(t => t.Locale);
        foreach (var current in _translations.ToList())
        {
            if (!next.Remove(current.Locale, out var t))
            {
                Retire(current.Locale, current.Slug, now);
                _translations.Remove(current);
                continue;
            }
            if (t.Slug != current.Slug)
                Retire(current.Locale, current.Slug, now);
            current.Set(t);
        }
        foreach (var t in next.Values)
            _translations.Add(new ProductTranslation(t));
        // Slug hiện hành lấy lại từ lịch sử thì không còn là redirect.
        _slugHistory.RemoveAll(h => _translations.Any(t => t.Locale == h.Locale && t.Slug == h.Slug));
        ProductType.Sync(_attributeValues, rows.Value.Rows, v => $"{v.AttributeId}|{v.Value}", r => $"{r.AttributeId}|{r.Value}",
            (r, _) => r, (_, _, _) => { });
        return (cleanTexts.Value, rows.Value.Inputs);
    }

    void Retire(string locale, string slug, DateTimeOffset now)
    {
        if (!_slugHistory.Any(h => h.Locale == locale && h.Slug == slug))
            _slugHistory.Add(new ProductSlugRedirect(locale, slug, now));
    }

    static Result<ProductText[]> ValidateTexts(IReadOnlyCollection<ProductText>? texts)
    {
        var clean = new List<ProductText>();
        foreach (var t in texts ?? [])
        {
            if (t is null || t.Locale is null || !TextRules.Locale().IsMatch(t.Locale) || t.Slug is null || !TextRules.Slug().IsMatch(t.Slug)
                || t.Slug.Length > SlugMaxLength || string.IsNullOrWhiteSpace(t.Name) || t.Name.Trim().Length > NameMaxLength
                || t.Description?.Length > DescriptionMaxLength || t.SeoTitle?.Trim().Length > SeoTitleMaxLength
                || t.SeoDescription?.Trim().Length > SeoDescriptionMaxLength || clean.Any(c => c.Locale == t.Locale))
                return ProductErrors.TranslationInvalid;
            clean.Add(t with { Name = t.Name.Trim(), Description = Blank(t.Description), SeoTitle = Blank(t.SeoTitle), SeoDescription = Blank(t.SeoDescription) });
        }
        return clean.Any(t => t.Locale == LocaleChain.Default) ? clean.ToArray() : ProductErrors.DefaultTranslationMissing;
    }

    static string? Blank(string? s) => string.IsNullOrWhiteSpace(s) ? null : s.Trim();

    static Result<(ProductAttributeValue[] Rows, AttributeValueInput[] Inputs)> ValidateValues(ProductType type, IReadOnlyCollection<AttributeValueInput>? values)
    {
        var rows = new List<ProductAttributeValue>();
        var inputs = new List<AttributeValueInput>();
        foreach (var input in values ?? [])
        {
            var attribute = input is null ? null : type.Attributes.FirstOrDefault(a => a.Code == input.Code);
            if (attribute is null || attribute.Variant || inputs.Any(i => i.Code == input!.Code))
                return ProductErrors.AttributeValueInvalid;
            var normalized = Normalize(attribute, input!.Values ?? []);
            if (normalized is null)
                return ProductErrors.AttributeValueInvalid;
            rows.AddRange(normalized.Select(v => new ProductAttributeValue(attribute.Id, v)));
            inputs.Add(new AttributeValueInput(attribute.Code, normalized));
        }
        return (rows.ToArray(), inputs.ToArray());
    }

    // Giá trị chuẩn hoá theo kiểu; null nếu sai.
    static string[]? Normalize(ProductAttribute attribute, IReadOnlyList<string> values)
    {
        if (values.Count == 0 || values.Any(v => v is null) || attribute.DataType != AttributeTypes.MultiSelect && values.Count != 1)
            return null;
        var v = values[0];
        return attribute.DataType switch
        {
            AttributeTypes.Text => v.Trim() is { Length: > 0 and <= TextValueMaxLength } text ? [text] : null,
            AttributeTypes.Number => decimal.TryParse(v, NumberStyles.AllowLeadingSign | NumberStyles.AllowDecimalPoint, CultureInfo.InvariantCulture, out var d)
                ? [d.ToString("G29", CultureInfo.InvariantCulture)] : null,
            AttributeTypes.Boolean => v is "true" or "false" ? [v] : null,
            _ => values.Distinct().ToArray() is var codes && codes.All(c => attribute.Values.Any(a => a.Code == c)) ? codes : null,
        };
    }
}

/// <summary>Bản dịch của sản phẩm ở một locale (dòng <c>product_translation</c>, khoá <c>(product_id, locale)</c>).</summary>
public sealed class ProductTranslation
{
    ProductTranslation() { }

    internal ProductTranslation(ProductText t) => Set(t);

    /// <summary>Mã locale.</summary>
    public string Locale { get; private set; } = "";

    /// <summary>Tên hiển thị.</summary>
    public string Name { get; private set; } = "";

    /// <summary>Mô tả.</summary>
    public string? Description { get; private set; }

    /// <summary>Slug hiện hành, duy nhất theo locale.</summary>
    public string Slug { get; private set; } = "";

    /// <summary>Tiêu đề SEO.</summary>
    public string? SeoTitle { get; private set; }

    /// <summary>Mô tả SEO.</summary>
    public string? SeoDescription { get; private set; }

    internal void Set(ProductText t) => (Locale, Name, Description, Slug, SeoTitle, SeoDescription) = (t.Locale, t.Name, t.Description, t.Slug, t.SeoTitle, t.SeoDescription);
}

/// <summary>Slug đã thay của sản phẩm (dòng <c>product_slug_history</c>): URL cũ redirect 301 về slug hiện hành.</summary>
public sealed class ProductSlugRedirect
{
    internal ProductSlugRedirect(string locale, string slug, DateTimeOffset replacedAt) => (Locale, Slug, ReplacedAt) = (locale, slug, replacedAt);

    /// <summary>Mã locale.</summary>
    public string Locale { get; private set; }

    /// <summary>Slug cũ.</summary>
    public string Slug { get; private set; }

    /// <summary>Thời điểm bị thay.</summary>
    public DateTimeOffset ReplacedAt { get; private set; }
}

/// <summary>Một giá trị thuộc tính của sản phẩm (dòng <c>product_attribute_value</c>, khoá <c>(product_id, attribute_id, value)</c>).</summary>
public sealed class ProductAttributeValue
{
    internal ProductAttributeValue(Guid attributeId, string value) => (AttributeId, Value) = (attributeId, value);

    /// <summary>Thuộc tính của nhóm.</summary>
    public Guid AttributeId { get; private set; }

    /// <summary>Giá trị đã chuẩn hoá.</summary>
    public string Value { get; private set; }
}

/// <summary>Liên kết sản phẩm–bộ sưu tập/thẻ (dòng <c>product_taxon</c>).</summary>
public sealed class ProductTaxonLink
{
    internal ProductTaxonLink(Guid taxonId) => TaxonId = taxonId;

    /// <summary>Taxon.</summary>
    public Guid TaxonId { get; private set; }
}

/// <summary>Biến thể của sản phẩm (dòng <c>product_variant</c>, SKU duy nhất toàn hệ thống); tổ hợp ở <c>product_variant_option</c>.</summary>
public sealed class ProductVariant
{
    readonly List<ProductVariantOption> _options = [];
    readonly List<ProductVariantPrice> _priceHistory = [];

    ProductVariant() { }

    internal ProductVariant(Guid id, string sku, IEnumerable<ProductVariantOption> options, VariantData data)
    {
        (Id, Sku, Active) = (id, sku, true);
        _options.AddRange(options);
        Set(data);
    }

    /// <summary>Id (UUIDv7); service khác tham chiếu biến thể bằng Id này.</summary>
    public Guid Id { get; private set; }

    /// <summary>SKU (chữ hoa), không đổi sau khi tạo.</summary>
    public string Sku { get; private set; } = "";

    /// <summary>Chế độ theo dõi (<see cref="TrackingModes"/>).</summary>
    public string TrackingMode { get; private set; } = TrackingModes.Sku;

    /// <summary>Phương thức cung cấp (<see cref="SupplyMethods"/>).</summary>
    public string SupplyMethod { get; private set; } = SupplyMethods.StockOnly;

    /// <summary>Đang bán được; <c>false</c> = đã vô hiệu (không đặt mới, không hiện để chọn).</summary>
    public bool Active { get; internal set; }

    /// <summary>Khối lượng (gram).</summary>
    public int? WeightGrams { get; private set; }

    /// <summary>Dài (mm).</summary>
    public int? LengthMm { get; private set; }

    /// <summary>Rộng (mm).</summary>
    public int? WidthMm { get; private set; }

    /// <summary>Cao (mm).</summary>
    public int? HeightMm { get; private set; }

    /// <summary>Khoá object ảnh theo thứ tự hiển thị.</summary>
    public string[] Images { get; private set; } = [];

    /// <summary>Tổ hợp giá trị thuộc tính tạo biến thể (không đổi sau khi tạo).</summary>
    public IReadOnlyList<ProductVariantOption> Options => _options;

    /// <summary>Giá bán hiện hành (VND); <c>null</c> = chưa đặt giá, chưa bán được.</summary>
    public long? Price { get; private set; }

    /// <summary>Cấu phần chi phí ước tính; <c>null</c> = chưa ước tính. Không ảnh hưởng <see cref="Price"/>.</summary>
    public CostEstimate? Cost { get; internal set; }

    /// <summary>Lịch sử đặt giá theo thứ tự thời gian (chỉ ghi thêm).</summary>
    /// <remarks>ponytail: nạp cùng aggregate; tách đọc riêng nếu một biến thể có hàng nghìn lần đổi giá.</remarks>
    public IReadOnlyList<ProductVariantPrice> PriceHistory => _priceHistory;

    internal void SetPrice(ProductVariantPrice entry)
    {
        Price = entry.Price;
        _priceHistory.Add(entry);
    }

    internal void Set(VariantData d) =>
        (TrackingMode, SupplyMethod, WeightGrams, LengthMm, WidthMm, HeightMm, Images) =
        (d.TrackingMode, d.SupplyMethod, d.WeightGrams, d.LengthMm, d.WidthMm, d.HeightMm, d.Images.ToArray());
}

/// <summary>Một lần chuyển trạng thái của sản phẩm (dòng <c>product_status_history</c>, chỉ ghi thêm).</summary>
public sealed class ProductStatusChange
{
    internal ProductStatusChange(Guid id, string fromStatus, string toStatus, string actor, string? reason, DateTimeOffset changedAt) =>
        (Id, FromStatus, ToStatus, Actor, Reason, ChangedAt) = (id, fromStatus, toStatus, actor, reason, changedAt);

    /// <summary>Id (UUIDv7).</summary>
    public Guid Id { get; private set; }

    /// <summary>Trạng thái trước.</summary>
    public string FromStatus { get; private set; }

    /// <summary>Trạng thái sau.</summary>
    public string ToStatus { get; private set; }

    /// <summary>Người thực hiện (<c>sub</c>).</summary>
    public string Actor { get; private set; }

    /// <summary>Lý do (từ chối, tạm dừng…).</summary>
    public string? Reason { get; private set; }

    /// <summary>Thời điểm (UTC).</summary>
    public DateTimeOffset ChangedAt { get; private set; }
}

/// <summary>Một lần đặt giá của biến thể (dòng <c>product_variant_price</c>, chỉ ghi thêm).</summary>
public sealed class ProductVariantPrice
{
    internal ProductVariantPrice(Guid id, long price, string changedBy, DateTimeOffset changedAt) =>
        (Id, Price, ChangedBy, ChangedAt) = (id, price, changedBy, changedAt);

    /// <summary>Id (UUIDv7).</summary>
    public Guid Id { get; private set; }

    /// <summary>Giá đặt (VND).</summary>
    public long Price { get; private set; }

    /// <summary>Người đặt (<c>sub</c>, hoặc <c>system</c>).</summary>
    public string ChangedBy { get; private set; }

    /// <summary>Thời điểm đặt (UTC).</summary>
    public DateTimeOffset ChangedAt { get; private set; }
}

/// <summary>Một giá trị trong tổ hợp của biến thể (dòng <c>product_variant_option</c>, khoá <c>(variant_id, attribute_id)</c>).</summary>
public sealed class ProductVariantOption
{
    internal ProductVariantOption(Guid attributeId, string value) => (AttributeId, Value) = (attributeId, value);

    /// <summary>Thuộc tính tạo biến thể của nhóm.</summary>
    public Guid AttributeId { get; private set; }

    /// <summary>Mã giá trị cho phép.</summary>
    public string Value { get; private set; }
}

/// <summary>Biến thể vừa được tạo, sửa hoặc đổi trạng thái hoạt động; mang trạng thái đầy đủ (ghi audit, phát <c>catalog.VariantChanged.v1</c>).</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Sku">SKU.</param>
/// <param name="Options">Tổ hợp (thuộc tính, mã giá trị).</param>
/// <param name="TrackingMode">Chế độ theo dõi.</param>
/// <param name="SupplyMethod">Phương thức cung cấp.</param>
/// <param name="Active">Đang bán được.</param>
/// <param name="WeightGrams">Khối lượng (gram).</param>
/// <param name="LengthMm">Dài (mm).</param>
/// <param name="WidthMm">Rộng (mm).</param>
/// <param name="HeightMm">Cao (mm).</param>
/// <param name="Images">Khoá object ảnh.</param>
public sealed record ProductVariantChanged(Guid ProductId, Guid VariantId, string Sku, IReadOnlyList<AttributeUsage> Options, string TrackingMode,
    string SupplyMethod, bool Active,
    int? WeightGrams, int? LengthMm, int? WidthMm, int? HeightMm, IReadOnlyList<string> Images) : IDomainEvent;

/// <summary>Giá bán của biến thể vừa đổi (ghi audit).</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Sku">SKU.</param>
/// <param name="OldPrice">Giá trước (<c>null</c> nếu lần đầu).</param>
/// <param name="Price">Giá mới (VND).</param>
/// <param name="ChangedBy">Người đổi.</param>
/// <param name="ChangedAt">Thời điểm đổi.</param>
public sealed record ProductVariantPriceChanged(Guid ProductId, Guid VariantId, string Sku, long? OldPrice, long Price, string ChangedBy,
    DateTimeOffset ChangedAt) : IDomainEvent;

/// <summary>Cấu phần chi phí ước tính của biến thể vừa đổi (ghi audit; không phát ra ngoài service).</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể.</param>
/// <param name="Cost">Cấu phần mới.</param>
public sealed record ProductVariantCostChanged(Guid ProductId, Guid VariantId, CostEstimate Cost) : IDomainEvent;

/// <summary>Trạng thái xuất bản của sản phẩm vừa đổi (ghi audit).</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="FromStatus">Trạng thái trước.</param>
/// <param name="ToStatus">Trạng thái sau.</param>
/// <param name="Actor">Người thực hiện.</param>
/// <param name="Reason">Lý do.</param>
/// <param name="ChangedAt">Thời điểm.</param>
public sealed record ProductStatusChanged(Guid ProductId, string FromStatus, string ToStatus, string Actor, string? Reason, DateTimeOffset ChangedAt) : IDomainEvent;

/// <summary>Sản phẩm nháp vừa được tạo (ghi audit).</summary>
/// <param name="ProductId">Id.</param>
/// <param name="ProductTypeId">Nhóm.</param>
/// <param name="CategoryId">Danh mục.</param>
/// <param name="Translations">Bản dịch.</param>
/// <param name="Attributes">Giá trị thuộc tính đã chuẩn hoá.</param>
public sealed record ProductCreated(Guid ProductId, Guid ProductTypeId, Guid CategoryId, IReadOnlyList<ProductText> Translations,
    IReadOnlyList<AttributeValueInput> Attributes) : IDomainEvent;

/// <summary>Sản phẩm nháp vừa được sửa (ghi audit).</summary>
/// <param name="ProductId">Id.</param>
/// <param name="ProductTypeId">Nhóm.</param>
/// <param name="CategoryId">Danh mục.</param>
/// <param name="Translations">Bộ bản dịch mới.</param>
/// <param name="Attributes">Bộ giá trị thuộc tính mới.</param>
public sealed record ProductUpdated(Guid ProductId, Guid ProductTypeId, Guid CategoryId, IReadOnlyList<ProductText> Translations,
    IReadOnlyList<AttributeValueInput> Attributes) : IDomainEvent;

/// <summary>Bộ sưu tập/thẻ của sản phẩm vừa được thay (ghi audit).</summary>
/// <param name="ProductId">Id.</param>
/// <param name="TaxonIds">Trọn danh sách mới.</param>
/// <param name="ChangedAt">Thời điểm.</param>
public sealed record ProductTaxaChanged(Guid ProductId, IReadOnlyList<Guid> TaxonIds, DateTimeOffset ChangedAt) : IDomainEvent;
