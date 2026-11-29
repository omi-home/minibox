-- Seed demo catalog (spec §4.6, §7.2): 5.000 SKU tiếng Việt đã published + search_document, để đo tìm kiếm bằng k6 (perf/README.md).
-- Chỉ dev/staging (database/seed/run.mjs chặn production). Chạy lại là no-op nếu nhóm 'demo-search' đã có.
SET LOCAL search_path = catalog, extensions;

DO $seed$
DECLARE
  type_id uuid := gen_random_uuid();
  cats    text[] := ARRAY['Đèn ngủ', 'Giá đỡ điện thoại', 'Hộp đựng bút', 'Móc khóa', 'Mô hình robot', 'Chậu cây mini', 'Khung ảnh', 'Kệ sách mini', 'Bình hoa', 'Đồ chơi xếp hình'];
  mats    text[] := ARRAY['gốm', 'gỗ sồi', 'nhựa PLA', 'nhựa PETG', 'kim loại'];
  colors  text[] := ARRAY['trắng', 'đen', 'xanh dương', 'xanh lá', 'đỏ', 'vàng', 'hồng', 'xám'];
  supply  text[] := ARRAY['stock_only', 'made_to_order', 'stock_then_make'];
  cat_ids uuid[] := ARRAY(SELECT gen_random_uuid() FROM generate_series(1, 10));
  i int;
BEGIN
  IF EXISTS (SELECT 1 FROM product_type WHERE code = 'demo-search') THEN
    RAISE NOTICE 'Seed catalog demo đã có, bỏ qua.';
    RETURN;
  END IF;

  INSERT INTO product_type (id, code, sort_order, version, requires_safety_info) VALUES (type_id, 'demo-search', 0, 0, false);
  FOR i IN 1..10 LOOP
    INSERT INTO category (id, sort_order, version) VALUES (cat_ids[i], i, 0);
    INSERT INTO category_translation (category_id, locale, name, slug) VALUES (cat_ids[i], 'vi', cats[i], 'demo-danh-muc-' || i);
  END LOOP;

  CREATE TEMP TABLE demo_sku ON COMMIT DROP AS
  SELECT n, gen_random_uuid() AS product_id, gen_random_uuid() AS variant_id,
         cat_ids[1 + (n % 10)] AS category_id,
         cats[1 + (n % 10)] || ' ' || mats[1 + (n / 10 % 5)] || ' ' || colors[1 + (n / 50 % 8)] || ' mẫu ' || lpad(n::text, 4, '0') AS name,
         'DEMO-' || lpad(n::text, 5, '0') AS sku
  FROM generate_series(1, 5000) AS n;

  INSERT INTO product (id, product_type_id, category_id, status, version) SELECT product_id, type_id, category_id, 'published', 0 FROM demo_sku;
  INSERT INTO product_translation (product_id, locale, name, slug) SELECT product_id, 'vi', name, 'demo-sp-' || n FROM demo_sku;
  INSERT INTO product_variant (id, product_id, sku, tracking_mode, active, supply_method, price)
    SELECT variant_id, product_id, sku, 'sku', true, supply[1 + (n % 3)], 50000 + (n % 200) * 5000 FROM demo_sku;
  INSERT INTO search_document (variant_id, locale, product_id, sku, name_norm)
    SELECT variant_id, 'vi', product_id, sku, lower(unaccent(name)) FROM demo_sku;
  INSERT INTO available_stock (variant_id, available, updated_at)
    SELECT variant_id, n % 20, now() FROM demo_sku WHERE n % 3 <> 1;
END
$seed$;

ANALYZE search_document;
