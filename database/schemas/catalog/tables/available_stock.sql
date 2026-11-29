-- Bảng available_stock (migration 0010_supply-method.sql).
CREATE TABLE available_stock (
  variant_id uuid        PRIMARY KEY REFERENCES product_variant (id),
  available  integer     NOT NULL CHECK (available >= 0),
  updated_at timestamptz NOT NULL
);
