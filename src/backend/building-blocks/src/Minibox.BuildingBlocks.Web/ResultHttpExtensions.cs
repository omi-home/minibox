using Microsoft.AspNetCore.Http;
using Minibox.BuildingBlocks.Domain;

namespace Minibox.BuildingBlocks.Web;

/// <summary>Ánh xạ <see cref="Result"/> sang phản hồi HTTP; lỗi thành ProblemDetails (RFC 9457).</summary>
public static class ResultHttpExtensions
{
    /// <summary>Thành công → 204; thất bại → ProblemDetails.</summary>
    /// <param name="result">Kết quả lệnh.</param>
    /// <returns>Phản hồi HTTP.</returns>
    public static IResult ToHttpResult(this Result result) => result.IsSuccess ? Results.NoContent() : Problem(result.Error);

    /// <summary>Thành công → 200 kèm giá trị; thất bại → ProblemDetails.</summary>
    /// <typeparam name="T">Kiểu giá trị.</typeparam>
    /// <param name="result">Kết quả lệnh/truy vấn.</param>
    /// <returns>Phản hồi HTTP.</returns>
    public static IResult ToHttpResult<T>(this Result<T> result) => result.IsSuccess ? Results.Ok(result.Value) : Problem(result.Error);

    /// <summary>Thành công → phản hồi do <paramref name="onSuccess"/> dựng (file, nội dung không phải JSON…); thất bại → ProblemDetails.</summary>
    /// <typeparam name="T">Kiểu giá trị.</typeparam>
    /// <param name="result">Kết quả truy vấn.</param>
    /// <param name="onSuccess">Dựng phản hồi từ giá trị.</param>
    /// <returns>Phản hồi HTTP.</returns>
    public static IResult ToHttpResult<T>(this Result<T> result, Func<T, IResult> onSuccess) => result.IsSuccess ? onSuccess(result.Value) : Problem(result.Error);

    /// <summary>Mã HTTP theo loại lỗi.</summary>
    /// <param name="type">Loại lỗi.</param>
    /// <returns>400, 401, 404, 409, 403 hoặc 422.</returns>
    public static int StatusCode(ErrorType type) => type switch
    {
        ErrorType.Validation => StatusCodes.Status400BadRequest,
        ErrorType.NotFound => StatusCodes.Status404NotFound,
        ErrorType.Conflict => StatusCodes.Status409Conflict,
        ErrorType.Forbidden => StatusCodes.Status403Forbidden,
        ErrorType.Unauthorized => StatusCodes.Status401Unauthorized,
        _ => StatusCodes.Status422UnprocessableEntity,
    };

    /// <summary>Dựng ProblemDetails: <c>title</c> = mã lỗi ổn định, <c>detail</c> = mô tả, thêm trường <c>code</c> (và <c>details</c> nếu có).</summary>
    /// <param name="error">Lỗi nghiệp vụ.</param>
    /// <returns>Phản hồi <c>application/problem+json</c>.</returns>
    public static IResult Problem(Error error) => Results.Problem(
        statusCode: StatusCode(error.Type),
        title: error.Code,
        detail: error.Message,
        extensions: error.Details is null
            ? new Dictionary<string, object?> { ["code"] = error.Code }
            : new Dictionary<string, object?> { ["code"] = error.Code, ["details"] = error.Details });
}
