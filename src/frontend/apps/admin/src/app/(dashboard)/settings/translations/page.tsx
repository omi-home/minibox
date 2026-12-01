import { Alert, PageHeader } from "@minibox/ui";
import { bff } from "@/lib/bff";
import {
  buildKeys,
  NAMESPACES,
  summarize,
  TRANSLATIONS_DESCRIPTION,
  TRANSLATIONS_TITLE,
} from "@/features/localization/services/translations";
import { Translations } from "@/features/localization/components/translations";

type Search = { ns?: string; missing?: string; q?: string };

/**
 * Màn quản lý bản dịch: chuỗi của một namespace theo key, mỗi locale một cột; lọc key thiếu theo locale, tìm, sửa nháp và
 * xuất bản theo locale. Số key thiếu và số nháp chờ xuất bản hiện ở đầu trang.
 *
 * @param props - `searchParams`: `ns` namespace (mặc định `admin`), `missing` locale cần lọc key thiếu, `q` từ khóa.
 * @returns Trang bản dịch, hoặc thông báo lỗi khi bff-admin không trả được bản dịch.
 */
const TranslationsPage = async ({ searchParams }: { searchParams: Promise<Search> }) => {
  const search = await searchParams;
  const namespace = NAMESPACES.find((n) => n.value === search.ns)?.value ?? NAMESPACES[0].value;
  // bff-admin tự rơi về locale đang bật khi người dùng không có quyền quản lý ngôn ngữ.
  const result = await (await bff()).GET("/api/settings/translations", { params: { query: { namespace } } }).catch(() => undefined);
  const header = <PageHeader title={TRANSLATIONS_TITLE} description={TRANSLATIONS_DESCRIPTION} />;
  if (!result?.data)
    return (
      <div className="flex w-full flex-col gap-6 px-4 py-6 sm:px-6 lg:px-8">
        {header}
        <Alert tone="danger" title={result?.response.status === 403 ? "Bạn chưa có quyền xem bản dịch" : "Chưa tải được bản dịch"}>
          {result?.response.status === 403 ? "Nhờ quản trị viên cấp quyền localization.message.manage." : "Tải lại trang sau ít phút."}
        </Alert>
      </div>
    );
  const { locales, messages } = result.data;
  const missing = locales.some((l) => l.code === search.missing) ? search.missing : undefined;
  return (
    <Translations
      namespace={namespace}
      locales={locales.map(({ code, name, enabled }) => ({
        code,
        name,
        enabled,
      }))}
      summary={summarize(
        messages,
        locales.map((l) => l.code),
      )}
      total={buildKeys(messages, {}).length}
      rows={buildKeys(messages, { missing, q: search.q })}
      missing={missing}
      q={search.q ?? ""}
    />
  );
};

export default TranslationsPage;
