namespace Minibox.BuildingBlocks.Domain.Tests;

public sealed class SeparationOfDutiesTests
{
    [Fact(DisplayName = "Người tạo trùng người duyệt bị từ chối (403); khác người, hoặc chưa biết người tạo, thì qua")]
    public void maker_must_differ_from_checker()
    {
        Assert.Equal(SeparationOfDuties.SameActor, SeparationOfDuties.Ensure("u1", "u1").Error);
        Assert.Equal(ErrorType.Forbidden, SeparationOfDuties.SameActor.Type);
        Assert.True(SeparationOfDuties.Ensure("u1", "u2").IsSuccess);
        Assert.True(SeparationOfDuties.Ensure(null, "u2").IsSuccess);
    }
}
