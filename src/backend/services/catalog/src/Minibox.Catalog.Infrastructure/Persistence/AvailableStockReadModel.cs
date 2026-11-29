using Microsoft.EntityFrameworkCore;
using Minibox.Catalog.Application.Abstractions;

namespace Minibox.Catalog.Infrastructure.Persistence;

/// <summary>Đọc tồn khả dụng từ read model <c>available_stock</c> (migration 0010); thiếu dòng = 0.</summary>
/// <remarks>Bảng chưa có entity EF (chỉ một cột đọc), nên dùng <c>SqlQuery</c> có tham số. M2: consumer sự kiện tồn của <c>inventory</c> ghi bảng này.</remarks>
/// <param name="db">DbContext của request.</param>
public sealed class AvailableStockReadModel(CatalogDbContext db) : IAvailableStock
{
    /// <inheritdoc/>
    public async Task<int> GetAsync(Guid variantId, CancellationToken cancellationToken = default) =>
        await db.Database.SqlQuery<int>($"SELECT available AS \"Value\" FROM available_stock WHERE variant_id = {variantId}")
            .SingleOrDefaultAsync(cancellationToken);
}
