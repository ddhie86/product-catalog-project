// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
package usecase_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dedysetiawan/product-catalog-project/internal/modules/product/domain"
	"github.com/dedysetiawan/product-catalog-project/internal/modules/product/usecase"
)

type fakeProductImageRepository struct {
	productExists  bool
	categoryExists bool
	images         []domain.ProductImage
	addErr         error
	replaceErr     error
	deleteImage    *domain.ProductImage
	oldCategoryID  string
	queued         []string
	retried        []string
	completed      []string
}

func (r *fakeProductImageRepository) ProductExists(context.Context, uuid.UUID) (bool, error) {
	return r.productExists, nil
}
func (r *fakeProductImageRepository) ListProductImages(context.Context, uuid.UUID) ([]domain.ProductImage, error) {
	return r.images, nil
}
func (r *fakeProductImageRepository) AddProductImage(_ context.Context, image *domain.ProductImage) error {
	if r.addErr == nil {
		image.IsMain = true
	}
	return r.addErr
}
func (*fakeProductImageRepository) SetProductImageMain(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (*fakeProductImageRepository) ReorderProductImages(context.Context, uuid.UUID, []uuid.UUID) error {
	return nil
}
func (r *fakeProductImageRepository) DeleteProductImage(context.Context, uuid.UUID, uuid.UUID) (*domain.ProductImage, error) {
	return r.deleteImage, nil
}
func (r *fakeProductImageRepository) CategoryExists(context.Context, uuid.UUID) (bool, error) {
	return r.categoryExists, nil
}
func (r *fakeProductImageRepository) ReplaceCategoryImage(context.Context, uuid.UUID, string, string) (string, error) {
	return r.oldCategoryID, r.replaceErr
}
func (*fakeProductImageRepository) DeleteCategoryImage(context.Context, uuid.UUID) (string, error) {
	return "", nil
}
func (r *fakeProductImageRepository) QueueDriveFileCleanup(_ context.Context, fileID string) error {
	r.queued = append(r.queued, fileID)
	return nil
}
func (*fakeProductImageRepository) PendingDriveFileCleanup(context.Context, int) ([]string, error) {
	return nil, nil
}
func (r *fakeProductImageRepository) RetryDriveFileCleanup(_ context.Context, fileID string) error {
	r.retried = append(r.retried, fileID)
	return nil
}
func (r *fakeProductImageRepository) CompleteDriveFileCleanup(_ context.Context, fileID string) error {
	r.completed = append(r.completed, fileID)
	return nil
}

type fakeProductImageStorage struct {
	result        domain.ProductImageUploadResult
	uploadErr     error
	deleteErr     error
	uploadedID    uuid.UUID
	categoryID    uuid.UUID
	deletedFileID []string
}

func (s *fakeProductImageStorage) UploadProductImage(_ context.Context, productID uuid.UUID, _ io.Reader, _, _ string) (domain.ProductImageUploadResult, error) {
	s.uploadedID = productID
	return s.result, s.uploadErr
}
func (s *fakeProductImageStorage) UploadCategoryImage(_ context.Context, categoryID uuid.UUID, _ io.Reader, _, _ string) (domain.ProductImageUploadResult, error) {
	s.categoryID = categoryID
	return s.result, s.uploadErr
}
func (s *fakeProductImageStorage) Delete(_ context.Context, fileID string) error {
	s.deletedFileID = append(s.deletedFileID, fileID)
	return s.deleteErr
}

func TestUploadProductImageRequiresExistingProductAndSetsFirstImageMain(t *testing.T) {
	repo := &fakeProductImageRepository{productExists: true}
	storage := &fakeProductImageStorage{result: domain.ProductImageUploadResult{FileID: "drive-1", ImageURL: "https://drive.example/image"}}
	uc := usecase.NewProductImageUsecase(repo, storage)
	productID := uuid.New()

	image, err := uc.UploadProductImage(context.Background(), productID, strings.NewReader("bytes"), "image/png", ".png")
	if err != nil {
		t.Fatal(err)
	}
	if storage.uploadedID != productID || image.ProductID != productID || image.DriveFileID != "drive-1" || !image.IsMain {
		t.Fatalf("upload result = %#v storage=%#v", image, storage)
	}
}

func TestUploadProductImageDoesNotCallDriveWhenEntityIsMissing(t *testing.T) {
	repo := &fakeProductImageRepository{}
	storage := &fakeProductImageStorage{}
	uc := usecase.NewProductImageUsecase(repo, storage)
	_, err := uc.UploadProductImage(context.Background(), uuid.New(), strings.NewReader("bytes"), "image/png", ".png")
	if err == nil || storage.uploadedID != uuid.Nil {
		t.Fatalf("error=%v storage=%#v", err, storage)
	}
}

func TestUploadProviderErrorIsSanitized(t *testing.T) {
	repo := &fakeProductImageRepository{productExists: true}
	storage := &fakeProductImageStorage{uploadErr: errors.New("provider response secret")}
	uc := usecase.NewProductImageUsecase(repo, storage)

	_, err := uc.UploadProductImage(context.Background(), uuid.New(), strings.NewReader("bytes"), "image/png", ".png")
	if err == nil || strings.Contains(err.Error(), "provider response secret") {
		t.Fatalf("provider error was not sanitized: %v", err)
	}
}

func TestUploadProductImageCleansOrphanWhenDatabaseInsertFails(t *testing.T) {
	repo := &fakeProductImageRepository{productExists: true, addErr: errors.New("database unavailable")}
	storage := &fakeProductImageStorage{result: domain.ProductImageUploadResult{FileID: "drive-orphan", ImageURL: "https://drive.example/image"}}
	uc := usecase.NewProductImageUsecase(repo, storage)

	_, err := uc.UploadProductImage(context.Background(), uuid.New(), strings.NewReader("bytes"), "image/png", ".png")
	if err == nil {
		t.Fatal("expected insert error")
	}
	if len(repo.queued) != 1 || repo.queued[0] != "drive-orphan" || len(storage.deletedFileID) != 1 || len(repo.completed) != 1 {
		t.Fatalf("cleanup state repo=%#v storage=%#v", repo, storage)
	}
}

func TestCategoryImageReplacementCleansPriorDriveFile(t *testing.T) {
	repo := &fakeProductImageRepository{categoryExists: true, oldCategoryID: "drive-old"}
	storage := &fakeProductImageStorage{result: domain.ProductImageUploadResult{FileID: "drive-new", ImageURL: "https://drive.example/new"}}
	uc := usecase.NewCategoryImageUsecase(repo, storage)
	categoryID := uuid.New()

	category, err := uc.UploadCategoryImage(context.Background(), categoryID, strings.NewReader("bytes"), "image/jpeg", ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	if category.CategoryID != categoryID || category.ImageURL != storage.result.ImageURL || storage.categoryID != categoryID {
		t.Fatalf("category=%#v storage=%#v", category, storage)
	}
	if len(storage.deletedFileID) != 1 || storage.deletedFileID[0] != "drive-old" {
		t.Fatalf("old file was not cleaned: %v", storage.deletedFileID)
	}
}

func TestFailedDriveCleanupIsQueuedAndDoesNotUndoDatabaseDelete(t *testing.T) {
	repo := &fakeProductImageRepository{deleteImage: &domain.ProductImage{DriveFileID: "drive-file"}}
	storage := &fakeProductImageStorage{deleteErr: errors.New("provider response secret")}
	uc := usecase.NewProductImageUsecase(repo, storage)

	if err := uc.DeleteProductImage(context.Background(), uuid.New(), uuid.New()); err != nil {
		t.Fatalf("DeleteProductImage() error = %v", err)
	}
	if len(storage.deletedFileID) != 1 || len(repo.retried) != 1 || repo.retried[0] != "drive-file" {
		t.Fatalf("failed cleanup was not retried: repo=%#v storage=%#v", repo, storage)
	}
}

func TestUnconfiguredImageStorageReturnsServiceUnavailable(t *testing.T) {
	repo := &fakeProductImageRepository{productExists: true}
	uc := usecase.NewProductImageUsecase(repo, nil)
	_, err := uc.UploadProductImage(context.Background(), uuid.New(), strings.NewReader("bytes"), "image/png", ".png")
	if err == nil || !strings.Contains(err.Error(), "image storage is not configured") {
		t.Fatalf("error = %v", err)
	}
}

type fakeCatalogProductRepository struct {
	domain.ProductRepository
	product *domain.Product
}

func (r *fakeCatalogProductRepository) FindByID(context.Context, uuid.UUID) (*domain.Product, error) {
	return r.product, nil
}

func TestProductDetailIncludesOrderedImageGallery(t *testing.T) {
	productID := uuid.New()
	repo := &fakeProductImageRepository{images: []domain.ProductImage{
		{ID: uuid.New(), ProductID: productID, ImageURL: "https://drive.example/main", IsMain: true, SortOrder: 0},
		{ID: uuid.New(), ProductID: productID, ImageURL: "https://drive.example/second", SortOrder: 1},
	}}
	catalog := usecase.NewCatalogUsecase(&fakeCatalogProductRepository{
		product: &domain.Product{ID: productID, ImageURL: repo.images[0].ImageURL},
	}, repo)

	product, err := catalog.GetProductDetail(context.Background(), productID)
	if err != nil {
		t.Fatal(err)
	}
	if len(product.Images) != 2 || product.Images[0].SortOrder != 0 || !product.Images[0].IsMain {
		t.Fatalf("product detail images = %#v", product.Images)
	}
}
