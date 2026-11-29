using System.Security.Cryptography;

namespace Minibox.BuildingBlocks.Application.Storage;

/// <summary>File cần kiểm.</summary>
/// <param name="Bucket">Bucket của service.</param>
/// <param name="QuarantineKey">Key client đã tải lên (prefix <c>quarantine/</c>).</param>
/// <param name="ReadyKey">Key dùng được khi đạt.</param>
/// <param name="ExpectedKind">Loại đã khai lúc xin URL (<see cref="FileSignatures.ContentTypes"/>).</param>
/// <param name="ExpectedSize">Dung lượng đã khai (byte).</param>
public sealed record QuarantinedFile(string Bucket, string QuarantineKey, string ReadyKey, string ExpectedKind, long ExpectedSize);

/// <summary>Kết quả kiểm.</summary>
/// <param name="RejectReason">Lý do từ chối (<see cref="QuarantineInspector"/> <c>Reject*</c>); <c>null</c> = đạt.</param>
/// <param name="Size">Dung lượng thật khi đạt.</param>
/// <param name="Sha256">SHA-256 (hex thường) khi đạt.</param>
public sealed record InspectionOutcome(string? RejectReason, long Size, string? Sha256)
{
    /// <summary>File đạt và đã nằm ở key dùng được.</summary>
    public bool Accepted => RejectReason is null;
}

/// <summary>Kiểm file trong quarantine (spec §7.1): chuyển sang key dùng được (client không ghi được) → đúng dung lượng khai → đúng định dạng thật
/// → ClamAV sạch. Không đạt thì xoá file, trả lý do; trạng thái upload mới quyết định file có dùng được hay không.</summary>
/// <remarks>Idempotent: lần giao lại sau khi đã chuyển (transaction ghi kết quả lỗi) thì kiểm lại bản ở key dùng được.
/// Lỗi hạ tầng (kho, ClamAV) ném ra để người gọi thử lại.</remarks>
/// <param name="storage">Kho object.</param>
/// <param name="scanner">Bộ quét mã độc.</param>
public sealed class QuarantineInspector(IObjectStorage storage, IMalwareScanner scanner)
{
    /// <summary>Chưa có file ở quarantine (client chưa PUT hoặc PUT lỗi).</summary>
    public const string RejectMissing = "missing";

    /// <summary>Dung lượng thật khác dung lượng đã khai.</summary>
    public const string RejectSize = "size_mismatch";

    /// <summary>Định dạng thật khác loại đã khai.</summary>
    public const string RejectFormat = "format_mismatch";

    /// <summary>ClamAV phát hiện mã độc.</summary>
    public const string RejectInfected = "infected";

    /// <summary>Kiểm một file.</summary>
    /// <param name="file">File cần kiểm.</param>
    /// <param name="cancellationToken">Huỷ thao tác.</param>
    /// <returns>Đạt kèm dung lượng + SHA-256 (file đã ở <see cref="QuarantinedFile.ReadyKey"/>), hoặc lý do từ chối (file đã bị xoá).</returns>
    public async Task<InspectionOutcome> InspectAsync(QuarantinedFile file, CancellationToken cancellationToken = default)
    {
        // Chuyển ra khỏi quarantine/ trước khi kiểm: presigned PUT còn hạn thì client vẫn ghi đè được quarantine/, kiểm ở đó rồi mới chuyển
        // thì bản bị đè giữa chừng lọt vào key dùng được (TOCTOU). Key dùng được client không ghi được, nên dung lượng/định dạng/quét/SHA-256
        // đều trên cùng một bản. Giao lại sau khi đã chuyển: kiểm lại bản ở key dùng được.
        if (await storage.SizeAsync(file.Bucket, file.QuarantineKey, cancellationToken) is not null)
            await storage.MoveAsync(file.Bucket, file.QuarantineKey, file.ReadyKey, cancellationToken);
        var key = file.ReadyKey;
        var size = await storage.SizeAsync(file.Bucket, key, cancellationToken);
        if (size is null)
            return new InspectionOutcome(RejectMissing, 0, null);
        if (size != file.ExpectedSize)
            return await RejectAsync(file.Bucket, key, RejectSize, cancellationToken);

        var header = new byte[(int)Math.Min(FileSignatures.HeaderLength, size.Value)];
        await using (var head = await storage.OpenReadAsync(file.Bucket, key, cancellationToken))
            await head.ReadExactlyAsync(header, cancellationToken);
        if (FileSignatures.Detect(header, size.Value) != file.ExpectedKind)
            return await RejectAsync(file.Bucket, key, RejectFormat, cancellationToken);

        using var sha = SHA256.Create();
        ScanVerdict verdict;
        await using (var content = await storage.OpenReadAsync(file.Bucket, key, cancellationToken))
        await using (var hashing = new CryptoStream(content, sha, CryptoStreamMode.Read))
            verdict = await scanner.ScanAsync(hashing, cancellationToken);
        if (!verdict.Clean)
            return await RejectAsync(file.Bucket, key, RejectInfected, cancellationToken);

        return new InspectionOutcome(null, size.Value, Convert.ToHexStringLower(sha.Hash!));
    }

    async Task<InspectionOutcome> RejectAsync(string bucket, string key, string reason, CancellationToken cancellationToken)
    {
        await storage.DeleteAsync(bucket, key, cancellationToken);
        return new InspectionOutcome(reason, 0, null);
    }
}
