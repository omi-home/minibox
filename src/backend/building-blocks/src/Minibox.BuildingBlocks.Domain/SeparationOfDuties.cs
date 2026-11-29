namespace Minibox.BuildingBlocks.Domain;

/// <summary>Phân tách nhiệm vụ (spec §3.6): người tạo/gửi một việc không được tự duyệt việc đó. Aggregate gọi trong bước duyệt.</summary>
/// <remarks>ponytail: luôn bật; thêm cờ bật/tắt theo loại nghiệp vụ (BRD §3) khi có loại nghiệp vụ đầu tiên cần tắt.</remarks>
public static class SeparationOfDuties
{
    /// <summary>Lỗi khi người duyệt cũng là người tạo/gửi.</summary>
    public static readonly Error SameActor = Error.Forbidden("SeparationOfDuties.SameActor", "Người tạo/gửi không được tự duyệt.");

    /// <summary>Kiểm người duyệt khác người tạo/gửi.</summary>
    /// <param name="maker">Người tạo/gửi (<c>sub</c>); <c>null</c> nếu không xác định (dữ liệu cũ) thì không chặn.</param>
    /// <param name="checker">Người đang duyệt (<c>sub</c>).</param>
    /// <returns>Thành công nếu khác người; lỗi <see cref="SameActor"/> nếu trùng.</returns>
    public static Result Ensure(string? maker, string checker) =>
        maker is not null && string.Equals(maker, checker, StringComparison.Ordinal) ? SameActor : Result.Success();
}
