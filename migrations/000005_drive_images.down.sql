DROP TABLE IF EXISTS drive_image_cleanup;
DROP TABLE IF EXISTS product_images;
ALTER TABLE categories
    DROP COLUMN IF EXISTS drive_file_id,
    DROP COLUMN IF EXISTS image_url;
