ALTER TABLE categories
    ADD COLUMN image_url TEXT,
    ADD COLUMN drive_file_id VARCHAR(255);

CREATE TABLE product_images (
    id            UUID PRIMARY KEY,
    product_id    UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    drive_file_id VARCHAR(255) NOT NULL UNIQUE,
    image_url     TEXT NOT NULL,
    is_main       BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order    INTEGER NOT NULL CHECK (sort_order >= 0),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX ux_product_images_one_main
    ON product_images (product_id) WHERE is_main;
CREATE INDEX ix_product_images_order
    ON product_images (product_id, sort_order, created_at);

CREATE TABLE drive_image_cleanup (
    drive_file_id VARCHAR(255) PRIMARY KEY,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    attempts      INTEGER NOT NULL DEFAULT 0,
    next_attempt  TIMESTAMPTZ NOT NULL DEFAULT now()
);
