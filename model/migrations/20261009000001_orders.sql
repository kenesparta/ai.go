CREATE TABLE orders (
    id          uuid        PRIMARY KEY,
    customer_id uuid        NOT NULL,
    status      text        NOT NULL CHECK (status IN ('placed', 'confirmed', 'shipped', 'cancelled')),
    street      text        NOT NULL,
    city        text        NOT NULL,
    postal_code text        NOT NULL,
    placed_at   timestamptz NOT NULL,
    shipped_at  timestamptz,
    CHECK ((status = 'shipped') = (shipped_at IS NOT NULL))
);

CREATE INDEX orders_customer_placed_at_idx ON orders (customer_id, placed_at DESC, id DESC);

CREATE TABLE order_lines (
    order_id         uuid     NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    position         smallint NOT NULL,
    sku              text     NOT NULL,
    quantity         integer  NOT NULL CHECK (quantity BETWEEN 1 AND 1000),
    unit_price_cents bigint   NOT NULL CHECK (unit_price_cents >= 0),
    currency         text     NOT NULL CHECK (currency IN ('eur', 'usd')),
    PRIMARY KEY (order_id, sku),
    UNIQUE (order_id, position)
);

CREATE TABLE catalog_items (
    sku              text   PRIMARY KEY,
    unit_price_cents bigint NOT NULL CHECK (unit_price_cents >= 0),
    currency         text   NOT NULL CHECK (currency IN ('eur', 'usd'))
);
