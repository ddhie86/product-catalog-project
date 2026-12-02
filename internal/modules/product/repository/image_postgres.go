// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/dedysetiawan/product-catalog-project/internal/modules/product/domain"
	"github.com/dedysetiawan/product-catalog-project/pkg/apperror"
)

var _ domain.ProductImageRepository = (*PostgresProductRepository)(nil)

func (r *PostgresProductRepository) ProductExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM products WHERE id=$1 AND deleted_at IS NULL)`, id).Scan(&exists)
	return exists, err
}

func (r *PostgresProductRepository) ListProductImages(ctx context.Context, productID uuid.UUID) ([]domain.ProductImage, error) {
	exists, err := r.ProductExists(ctx, productID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.NotFound("product not found")
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, product_id, drive_file_id, image_url, is_main, sort_order, created_at, updated_at
		FROM product_images WHERE product_id=$1 ORDER BY sort_order, created_at, id`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	images := make([]domain.ProductImage, 0)
	for rows.Next() {
		var image domain.ProductImage
		if err := rows.Scan(&image.ID, &image.ProductID, &image.DriveFileID, &image.ImageURL,
			&image.IsMain, &image.SortOrder, &image.CreatedAt, &image.UpdatedAt); err != nil {
			return nil, err
		}
		images = append(images, image)
	}
	return images, rows.Err()
}

func (r *PostgresProductRepository) AddProductImage(ctx context.Context, image *domain.ProductImage) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var productID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM products WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, image.ProductID).Scan(&productID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.NotFound("product not found")
		}
		return err
	}
	var count int
	var sortOrder int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*), COALESCE(MAX(sort_order)+1,0) FROM product_images WHERE product_id=$1`, image.ProductID).Scan(&count, &sortOrder); err != nil {
		return err
	}
	image.SortOrder = sortOrder
	image.IsMain = count == 0
	err = tx.QueryRow(ctx, `
		INSERT INTO product_images (id, product_id, drive_file_id, image_url, is_main, sort_order)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING created_at, updated_at`,
		image.ID, image.ProductID, image.DriveFileID, image.ImageURL, image.IsMain, image.SortOrder,
	).Scan(&image.CreatedAt, &image.UpdatedAt)
	if err != nil {
		return err
	}
	if image.IsMain {
		if _, err := tx.Exec(ctx, `UPDATE products SET image_url=$2, updated_at=now() WHERE id=$1`, image.ProductID, image.ImageURL); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *PostgresProductRepository) SetProductImageMain(ctx context.Context, productID, imageID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockProduct(ctx, tx, productID); err != nil {
		return err
	}
	var imageURL string
	if err := tx.QueryRow(ctx, `SELECT image_url FROM product_images WHERE id=$1 AND product_id=$2 FOR UPDATE`, imageID, productID).Scan(&imageURL); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.NotFound("product image not found")
		}
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE product_images SET is_main=FALSE, updated_at=now() WHERE product_id=$1 AND is_main`, productID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE product_images SET is_main=TRUE, updated_at=now() WHERE id=$1`, imageID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE products SET image_url=$2, updated_at=now() WHERE id=$1`, productID, imageURL); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *PostgresProductRepository) ReorderProductImages(ctx context.Context, productID uuid.UUID, imageIDs []uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockProduct(ctx, tx, productID); err != nil {
		return err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM product_images WHERE product_id=$1`, productID).Scan(&count); err != nil {
		return err
	}
	if count != len(imageIDs) {
		return apperror.BadRequest("reorder must include every product image exactly once")
	}
	tag, err := tx.Exec(ctx, `
		UPDATE product_images AS image SET sort_order = ordered.position::integer - 1, updated_at=now()
		FROM unnest($2::uuid[]) WITH ORDINALITY AS ordered(id, position)
		WHERE image.product_id=$1 AND image.id=ordered.id`, productID, imageIDs)
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != len(imageIDs) {
		return apperror.BadRequest("reorder must include every product image exactly once")
	}
	return tx.Commit(ctx)
}

func (r *PostgresProductRepository) DeleteProductImage(ctx context.Context, productID, imageID uuid.UUID) (*domain.ProductImage, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := lockProduct(ctx, tx, productID); err != nil {
		return nil, err
	}
	image, err := scanProductImage(tx.QueryRow(ctx, `
		SELECT id, product_id, drive_file_id, image_url, is_main, sort_order, created_at, updated_at
		FROM product_images WHERE id=$1 AND product_id=$2 FOR UPDATE`, imageID, productID))
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM product_images WHERE id=$1`, imageID); err != nil {
		return nil, err
	}
	if image.IsMain {
		var replacementID uuid.UUID
		var replacementURL string
		err := tx.QueryRow(ctx, `
			SELECT id, image_url FROM product_images WHERE product_id=$1
			ORDER BY sort_order, created_at, id LIMIT 1 FOR UPDATE`, productID).Scan(&replacementID, &replacementURL)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if _, err := tx.Exec(ctx, `UPDATE products SET image_url='', updated_at=now() WHERE id=$1`, productID); err != nil {
				return nil, err
			}
		case err != nil:
			return nil, err
		default:
			if _, err := tx.Exec(ctx, `UPDATE product_images SET is_main=TRUE, updated_at=now() WHERE id=$1`, replacementID); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE products SET image_url=$2, updated_at=now() WHERE id=$1`, productID, replacementURL); err != nil {
				return nil, err
			}
		}
	}
	if err := queueCleanupTx(ctx, tx, image.DriveFileID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return image, nil
}

func (r *PostgresProductRepository) ReplaceCategoryImage(ctx context.Context, categoryID uuid.UUID, fileID, imageURL string) (string, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var oldFileID string
	err = tx.QueryRow(ctx, `SELECT COALESCE(drive_file_id, '') FROM categories WHERE id=$1 FOR UPDATE`, categoryID).Scan(&oldFileID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperror.NotFound("category not found")
	}
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE categories SET drive_file_id=$2, image_url=$3 WHERE id=$1`, categoryID, fileID, imageURL); err != nil {
		return "", err
	}
	if oldFileID != "" && oldFileID != fileID {
		if err := queueCleanupTx(ctx, tx, oldFileID); err != nil {
			return "", err
		}
	}
	return oldFileID, tx.Commit(ctx)
}

func (r *PostgresProductRepository) DeleteCategoryImage(ctx context.Context, categoryID uuid.UUID) (string, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var fileID string
	err = tx.QueryRow(ctx, `SELECT COALESCE(drive_file_id, '') FROM categories WHERE id=$1 FOR UPDATE`, categoryID).Scan(&fileID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperror.NotFound("category not found")
	}
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE categories SET image_url=NULL, drive_file_id=NULL WHERE id=$1`, categoryID); err != nil {
		return "", err
	}
	if err := queueCleanupTx(ctx, tx, fileID); err != nil {
		return "", err
	}
	return fileID, tx.Commit(ctx)
}

func (r *PostgresProductRepository) QueueDriveFileCleanup(ctx context.Context, fileID string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO drive_image_cleanup (drive_file_id) VALUES ($1)
		ON CONFLICT (drive_file_id) DO NOTHING`, fileID)
	return err
}

func (r *PostgresProductRepository) PendingDriveFileCleanup(ctx context.Context, limit int) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT drive_file_id FROM drive_image_cleanup
		WHERE next_attempt <= now() ORDER BY created_at LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *PostgresProductRepository) RetryDriveFileCleanup(ctx context.Context, fileID string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE drive_image_cleanup
		SET attempts=attempts+1,
		    next_attempt=now() + make_interval(secs => LEAST(3600, 60 * power(2, LEAST(attempts, 6)))::int)
		WHERE drive_file_id=$1`, fileID)
	return err
}

func (r *PostgresProductRepository) CompleteDriveFileCleanup(ctx context.Context, fileID string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM drive_image_cleanup WHERE drive_file_id=$1`, fileID)
	return err
}

func lockProduct(ctx context.Context, tx pgx.Tx, productID uuid.UUID) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM products WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, productID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.NotFound("product not found")
	}
	return err
}

func scanProductImage(row pgx.Row) (*domain.ProductImage, error) {
	var image domain.ProductImage
	err := row.Scan(&image.ID, &image.ProductID, &image.DriveFileID, &image.ImageURL,
		&image.IsMain, &image.SortOrder, &image.CreatedAt, &image.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.NotFound("product image not found")
	}
	if err != nil {
		return nil, err
	}
	return &image, nil
}

func queueCleanupTx(ctx context.Context, tx pgx.Tx, fileID string) error {
	if fileID == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO drive_image_cleanup (drive_file_id) VALUES ($1)
		ON CONFLICT (drive_file_id) DO NOTHING`, fileID)
	return err
}
