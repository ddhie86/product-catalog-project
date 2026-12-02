// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
package usecase

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/dedysetiawan/product-catalog-project/internal/modules/product/domain"
	"github.com/dedysetiawan/product-catalog-project/pkg/apperror"
)

type imageUsecase struct {
	repo    domain.ProductImageRepository
	storage domain.ProductImageStorage
}

func NewProductImageUsecase(repo domain.ProductImageRepository, storage domain.ProductImageStorage) domain.ProductImageUsecase {
	return &imageUsecase{repo: repo, storage: storage}
}

func NewCategoryImageUsecase(repo domain.ProductImageRepository, storage domain.ProductImageStorage) domain.CategoryImageUsecase {
	return &imageUsecase{repo: repo, storage: storage}
}

func NewImageCleanupWorker(repo domain.ProductImageRepository, storage domain.ProductImageStorage) domain.ImageCleanupWorker {
	return &imageUsecase{repo: repo, storage: storage}
}

func (u *imageUsecase) ListProductImages(ctx context.Context, productID uuid.UUID) ([]domain.ProductImage, error) {
	return u.repo.ListProductImages(ctx, productID)
}

func (u *imageUsecase) UploadProductImage(ctx context.Context, productID uuid.UUID, content io.Reader, contentType, extension string) (*domain.ProductImage, error) {
	exists, err := u.repo.ProductExists(ctx, productID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.NotFound("product not found")
	}
	if u.storage == nil {
		return nil, imageStorageUnavailable()
	}
	result, err := u.storage.UploadProductImage(ctx, productID, content, contentType, extension)
	if err != nil {
		slog.Error("product image upload failed", "outcome", "failure")
		u.queueOrphan(ctx, result.FileID)
		return nil, apperror.New("IMAGE_UPLOAD_FAILED", "image upload failed", 502)
	}
	if result.FileID == "" || result.ImageURL == "" {
		slog.Error("product image upload failed", "outcome", "failure")
		u.queueOrphan(ctx, result.FileID)
		return nil, apperror.New("IMAGE_UPLOAD_FAILED", "image upload failed", 502)
	}
	image := &domain.ProductImage{
		ID:          uuid.New(),
		ProductID:   productID,
		DriveFileID: result.FileID,
		FileID:      result.FileID,
		Name:        result.Name,
		ImageURL:    result.ImageURL,
	}
	if err := u.repo.AddProductImage(ctx, image); err != nil {
		u.queueOrphan(ctx, result.FileID)
		return nil, err
	}
	slog.Info("product image upload succeeded", "outcome", "success", "file_id", result.FileID)
	return image, nil
}

func (u *imageUsecase) SetProductImageMain(ctx context.Context, productID, imageID uuid.UUID) error {
	return u.repo.SetProductImageMain(ctx, productID, imageID)
}

func (u *imageUsecase) ReorderProductImages(ctx context.Context, productID uuid.UUID, imageIDs []uuid.UUID) error {
	return u.repo.ReorderProductImages(ctx, productID, imageIDs)
}

func (u *imageUsecase) DeleteProductImage(ctx context.Context, productID, imageID uuid.UUID) error {
	image, err := u.repo.DeleteProductImage(ctx, productID, imageID)
	if err != nil {
		return err
	}
	u.processCleanupFile(ctx, image.DriveFileID)
	return nil
}

func (u *imageUsecase) UploadCategoryImage(ctx context.Context, categoryID uuid.UUID, content io.Reader, contentType, extension string) (*domain.ProductImageUploadResult, error) {
	exists, err := u.repo.CategoryExists(ctx, categoryID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.NotFound("category not found")
	}
	if u.storage == nil {
		return nil, imageStorageUnavailable()
	}
	result, err := u.storage.UploadCategoryImage(ctx, categoryID, content, contentType, extension)
	if err != nil {
		slog.Error("category image upload failed", "outcome", "failure")
		u.queueOrphan(ctx, result.FileID)
		return nil, apperror.New("IMAGE_UPLOAD_FAILED", "image upload failed", 502)
	}
	if result.FileID == "" || result.ImageURL == "" {
		slog.Error("category image upload failed", "outcome", "failure")
		u.queueOrphan(ctx, result.FileID)
		return nil, apperror.New("IMAGE_UPLOAD_FAILED", "image upload failed", 502)
	}
	oldFileID, err := u.repo.ReplaceCategoryImage(ctx, categoryID, result.FileID, result.ImageURL)
	if err != nil {
		u.queueOrphan(ctx, result.FileID)
		return nil, err
	}
	u.processCleanupFile(ctx, oldFileID)
	slog.Info("category image upload succeeded", "outcome", "success", "file_id", result.FileID)
	result.CategoryID = categoryID
	return &result, nil
}

func (u *imageUsecase) DeleteCategoryImage(ctx context.Context, categoryID uuid.UUID) error {
	fileID, err := u.repo.DeleteCategoryImage(ctx, categoryID)
	if err != nil {
		return err
	}
	u.processCleanupFile(ctx, fileID)
	return nil
}

func (u *imageUsecase) RunCleanup(ctx context.Context, interval time.Duration) {
	if u.storage == nil {
		return
	}
	u.cleanupBatch(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			u.cleanupBatch(ctx)
		}
	}
}

func (u *imageUsecase) queueOrphan(ctx context.Context, fileID string) {
	if fileID == "" {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := u.repo.QueueDriveFileCleanup(cleanupCtx, fileID); err != nil {
		slog.Error("image cleanup could not be queued", "outcome", "failure", "file_id", fileID)
	}
	u.processCleanupFile(cleanupCtx, fileID)
}

func (u *imageUsecase) processCleanupFile(ctx context.Context, fileID string) {
	if fileID == "" || u.storage == nil {
		return
	}
	if err := u.storage.Delete(ctx, fileID); err != nil {
		slog.Error("image cleanup failed", "outcome", "failure", "file_id", fileID)
		if retryErr := u.repo.RetryDriveFileCleanup(ctx, fileID); retryErr != nil {
			slog.Error("image cleanup retry could not be scheduled", "outcome", "failure", "file_id", fileID)
		}
		return
	}
	if err := u.repo.CompleteDriveFileCleanup(ctx, fileID); err != nil {
		slog.Error("image cleanup completion could not be recorded", "outcome", "failure", "file_id", fileID)
		return
	}
	slog.Info("image cleanup completed", "outcome", "success", "file_id", fileID)
}

func (u *imageUsecase) cleanupBatch(ctx context.Context) {
	fileIDs, err := u.repo.PendingDriveFileCleanup(ctx, 50)
	if err != nil {
		slog.Error("image cleanup queue could not be read", "outcome", "failure")
		return
	}
	for _, fileID := range fileIDs {
		if ctx.Err() != nil {
			return
		}
		u.processCleanupFile(ctx, fileID)
	}
}

func imageStorageUnavailable() error {
	return apperror.New("IMAGE_STORAGE_NOT_CONFIGURED", "image storage is not configured", 503)
}
