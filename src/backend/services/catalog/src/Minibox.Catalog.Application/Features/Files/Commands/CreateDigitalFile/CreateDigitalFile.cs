using FluentValidation;
using Minibox.BuildingBlocks.Application;
using Minibox.BuildingBlocks.Domain;
using Minibox.Catalog.Application.Abstractions;
using Minibox.Catalog.Domain.Aggregates.Files;
using Minibox.Catalog.Domain.Errors;

namespace Minibox.Catalog.Application.Features.Files.Commands.CreateDigitalFile;

/// <summary>Lệnh tạo file số liên kết sản phẩm/biến thể với phiên bản 1; cần quyền <see cref="CatalogPermissions.FileManage"/>,
/// gửi lặp cùng <c>Idempotency-Key</c> trả lại Id lần đầu.</summary>
/// <param name="ProductId">Sản phẩm.</param>
/// <param name="VariantId">Biến thể của sản phẩm, hoặc <c>null</c> = cả sản phẩm.</param>
/// <param name="Name">Tên hiển thị.</param>
/// <param name="UploadId">Upload file in đã đạt kiểm làm phiên bản 1.</param>
/// <param name="IdempotencyKey">Khoá do client sinh (header <c>Idempotency-Key</c>).</param>
public sealed record CreateDigitalFile(Guid ProductId, Guid? VariantId, string Name, Guid UploadId, string IdempotencyKey)
    : ICommand<Guid>, IIdempotentCommand, IRequirePermission
{
    /// <inheritdoc/>
    public string Permission => CatalogPermissions.FileManage;
}

/// <summary>Kiểm dữ liệu vào trước khi mở transaction.</summary>
public sealed class CreateDigitalFileValidator : AbstractValidator<CreateDigitalFile>
{
    /// <summary>Khai báo luật: có sản phẩm, upload và tên (giới hạn độ dài).</summary>
    public CreateDigitalFileValidator()
    {
        RuleFor(x => x.ProductId).NotEmpty();
        RuleFor(x => x.UploadId).NotEmpty();
        RuleFor(x => x.Name).NotEmpty().MaximumLength(DigitalFile.NameMaxLength);
    }
}

/// <summary>Kiểm sản phẩm/biến thể và upload rồi tạo <see cref="DigitalFile"/>.</summary>
/// <param name="files">Repository file số.</param>
/// <param name="products">Repository sản phẩm.</param>
/// <param name="uploads">Repository upload.</param>
/// <param name="user">Người gọi.</param>
/// <param name="time">Đồng hồ.</param>
public sealed class CreateDigitalFileHandler(IDigitalFileRepository files, IProductRepository products, IFileUploadRepository uploads,
    ICurrentUser user, TimeProvider time) : ICommandHandler<CreateDigitalFile, Guid>
{
    /// <inheritdoc/>
    /// <returns>Id file mới; lỗi <see cref="ProductErrors.NotFound"/>, <see cref="DigitalFileErrors.VariantNotInProduct"/>,
    /// <see cref="DigitalFileErrors.UploadNotReady"/>, <see cref="DigitalFileErrors.UploadAlreadyUsed"/> hoặc <see cref="DigitalFileErrors.NameInvalid"/>.</returns>
    public async ValueTask<Result<Guid>> Handle(CreateDigitalFile command, CancellationToken cancellationToken)
    {
        if (await products.GetAsync(command.ProductId, cancellationToken) is not { } product)
            return ProductErrors.NotFound;
        if (command.VariantId is { } variant && product.Variants.All(v => v.Id != variant))
            return DigitalFileErrors.VariantNotInProduct;
        if (await uploads.GetAsync(command.UploadId, cancellationToken) is not { } upload)
            return DigitalFileErrors.UploadNotReady;
        if (await files.UploadUsedAsync(upload.Id, cancellationToken))
            return DigitalFileErrors.UploadAlreadyUsed;
        var created = DigitalFile.Create(product.Id, command.VariantId, command.Name, upload, user.UserId ?? "system", time.GetUtcNow());
        if (created.IsFailure)
            return created.Error;
        await files.AddAsync(created.Value, cancellationToken);
        return created.Value.Id;
    }
}
