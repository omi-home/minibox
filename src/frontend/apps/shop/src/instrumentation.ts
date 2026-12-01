import { registerOTel } from "@vercel/otel";

/**
 * Bật OpenTelemetry cho app shop (spec §8.5): span của Next.js, fetch gửi kèm `traceparent` để trace nối sang bff-shop.
 * Xuất OTLP theo biến chuẩn `OTEL_EXPORTER_OTLP_ENDPOINT` (Collector); không có thì không gửi đi đâu.
 */
export function register(): void {
  registerOTel({
    serviceName: "shop",
    // Chỉ gắn traceparent cho http:// (BFF nội bộ trong mạng Compose / localhost khi dev); bên ngoài luôn https.
    instrumentationConfig: { fetch: { propagateContextUrls: [/^http:\/\//] } },
  });
}
