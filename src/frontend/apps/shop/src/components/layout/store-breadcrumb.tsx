"use client";
import { Breadcrumb, type BreadcrumbProps } from "@minibox/ui";
import Link from "next/link";

/**
 * Đường dẫn của trang shop gắn `next/link` (Server Component không truyền được hàm `Link` sang component client của design system).
 *
 * @param props - `items` từ gốc tới trang hiện tại; mục cuối không có `href`.
 * @returns Vùng điều hướng đường dẫn.
 */
export const StoreBreadcrumb = ({ items }: Pick<BreadcrumbProps, "items">) => <Breadcrumb link={Link} items={items} />;
