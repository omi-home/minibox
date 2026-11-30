using Minibox.Identity.Contracts.Events;
using Wolverine;
using Wolverine.RabbitMQ;

namespace Minibox.Identity.Infrastructure.Messaging;

/// <summary>Định tuyến integration event của identity ra RabbitMQ.</summary>
public static class IdentityMessaging
{
    /// <summary>Exchange fanout nhận <c>identity.AccountRegistered.v1</c>; service cần biết tài khoản mới bind một queue bền vào đây.</summary>
    public const string AccountRegisteredExchange = "identity.AccountRegistered.v1";

    /// <summary>Phát <see cref="AccountRegisteredV1"/> qua outbox tới exchange fanout <see cref="AccountRegisteredExchange"/>.</summary>
    /// <param name="options">Tuỳ chọn Wolverine đã gọi <c>UseMiniboxMessaging</c>.</param>
    public static void PublishIdentityEvents(this WolverineOptions options) =>
        options.PublishMessage<AccountRegisteredV1>().ToRabbitExchange(AccountRegisteredExchange, e =>
        {
            e.ExchangeType = ExchangeType.Fanout;
            e.IsDurable = true;
        });
}
