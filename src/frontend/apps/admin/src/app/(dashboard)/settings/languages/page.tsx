import { Alert, PageHeader } from "@minibox/ui";
import { bff } from "@/lib/bff";
import { LOCALES_DESCRIPTION, LOCALES_TITLE, NAMESPACES, summarize } from "@/features/localization/services/translations";
import { Locales } from "@/features/localization/components/locales";

/**
 * Màn quản lý ngôn ngữ: thêm, bật/tắt, sắp xếp, đặt locale fallback; kèm số key giao diện còn thiếu của từng ngôn ngữ.
 *
 * @returns Trang ngôn ngữ, hoặc thông báo lỗi khi bff-admin không trả được danh sách.
 */
const LocalesPage = async () => {
  const result = await (await bff()).GET("/api/settings/languages").catch(() => undefined);
  const header = <PageHeader title={LOCALES_TITLE} description={LOCALES_DESCRIPTION} />;
  if (!result?.data)
    return (
      <div className="flex w-full flex-col gap-6 px-4 py-6 sm:px-6 lg:px-8">
        {header}
        <Alert
          tone="danger"
          title={result?.response.status === 403 ? "Bạn chưa có quyền quản lý ngôn ngữ" : "Chưa tải được danh sách ngôn ngữ"}
        >
          {result?.response.status === 403 ? "Nhờ quản trị viên cấp quyền localization.locale.manage." : "Tải lại trang sau ít phút."}
        </Alert>
      </div>
    );
  const { locales, messages } = result.data;
  const codes = locales.map((l) => l.code);
  // Không có quyền xem bản dịch (messages null) thì không hiện số key thiếu, thay vì hiện 0 gây hiểu nhầm.
  const missing = messages
    ? Object.fromEntries(
        codes.map((c) => [
          c,
          NAMESPACES.reduce((sum, n) => sum + summarize(messages.filter((m) => m.namespace === n.value), codes)[c]!.missing, 0),
        ]),
      )
    : undefined;
  return (
    <Locales
      locales={[...locales]
        .sort((a, b) => Number(a.sortOrder) - Number(b.sortOrder) || a.code.localeCompare(b.code))
        .map((l) => ({
          ...l,
          sortOrder: Number(l.sortOrder),
          version: Number(l.version),
        }))}
      missing={missing}
    />
  );
};

export default LocalesPage;
