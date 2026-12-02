// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/dedysetiawan/product-catalog-project/internal/modules/product/domain"
	"github.com/dedysetiawan/product-catalog-project/pkg/middleware"
	"github.com/dedysetiawan/product-catalog-project/pkg/token"
)

type fakeProductImageUsecase struct {
	images       []domain.ProductImage
	uploadResult *domain.ProductImage
	err          error
	uploadCalls  int
	productID    uuid.UUID
}

func (u *fakeProductImageUsecase) ListProductImages(context.Context, uuid.UUID) ([]domain.ProductImage, error) {
	return u.images, u.err
}
func (u *fakeProductImageUsecase) UploadProductImage(_ context.Context, productID uuid.UUID, _ io.Reader, _, _ string) (*domain.ProductImage, error) {
	u.uploadCalls++
	u.productID = productID
	return u.uploadResult, u.err
}
func (u *fakeProductImageUsecase) SetProductImageMain(context.Context, uuid.UUID, uuid.UUID) error {
	return u.err
}
func (u *fakeProductImageUsecase) ReorderProductImages(context.Context, uuid.UUID, []uuid.UUID) error {
	return u.err
}
func (u *fakeProductImageUsecase) DeleteProductImage(context.Context, uuid.UUID, uuid.UUID) error {
	return u.err
}

type fakeCategoryImageUsecase struct {
	result *domain.ProductImageUploadResult
	err    error
}

func (u *fakeCategoryImageUsecase) UploadCategoryImage(context.Context, uuid.UUID, io.Reader, string, string) (*domain.ProductImageUploadResult, error) {
	return u.result, u.err
}
func (u *fakeCategoryImageUsecase) DeleteCategoryImage(context.Context, uuid.UUID) error {
	return u.err
}

type imagePermissionChecker map[string]bool

func (p imagePermissionChecker) HasPermission(_ context.Context, _ uuid.UUID, permission string) (bool, error) {
	return p[permission], nil
}

func TestProductImageUploadValidatesAndUsesProductID(t *testing.T) {
	productID := uuid.New()
	usecase := &fakeProductImageUsecase{uploadResult: &domain.ProductImage{ID: uuid.New(), ProductID: productID, ImageURL: "https://drive.google.com/image"}}
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Params = gin.Params{{Key: "id", Value: productID.String()}}
	context.Request = multipartUploadRequest(t, "/products/"+productID.String()+"/images", "image.jfif", []byte("\xff\xd8\xffjpeg-data"))

	NewProductImageHandler(usecase, 5<<20).Upload(context)
	if recorder.Code != http.StatusCreated || usecase.uploadCalls != 1 || usecase.productID != productID {
		t.Fatalf("status=%d calls=%d productID=%s body=%s", recorder.Code, usecase.uploadCalls, usecase.productID, recorder.Body.String())
	}
}

func TestProductImageUploadRejectsOversizeAndInvalidContent(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		content  []byte
		maxBytes int64
		status   int
	}{
		{name: "oversized", filename: "image.png", content: []byte("\x89PNG\r\n\x1a\nx"), maxBytes: 8, status: http.StatusRequestEntityTooLarge},
		{name: "unsupported format", filename: "image.svg", content: []byte("<svg/>"), maxBytes: 5 << 20, status: http.StatusUnsupportedMediaType},
		{name: "extension mismatch", filename: "image.jpg", content: []byte("\x89PNG\r\n\x1a\n"), maxBytes: 5 << 20, status: http.StatusUnsupportedMediaType},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usecase := &fakeProductImageUsecase{}
			recorder := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(recorder)
			context.Params = gin.Params{{Key: "id", Value: uuid.NewString()}}
			context.Request = multipartUploadRequest(t, "/products/id/images", tt.filename, tt.content)
			NewProductImageHandler(usecase, tt.maxBytes).Upload(context)
			if recorder.Code != tt.status || usecase.uploadCalls != 0 {
				t.Fatalf("status=%d calls=%d body=%s", recorder.Code, usecase.uploadCalls, recorder.Body.String())
			}
		})
	}
}

func TestProductImageRouteRequiresJWTAndProductsEdit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	manager := token.NewManager("test-secret-with-more-than-16-characters", time.Hour)
	adminID, productID := uuid.New(), uuid.New()
	usecase := &fakeProductImageUsecase{uploadResult: &domain.ProductImage{ID: uuid.New(), ProductID: productID, ImageURL: "https://drive.google.com/image"}}
	checker := imagePermissionChecker{"products:view": true}
	router := gin.New()
	admin := router.Group("/api/v1/admin", middleware.JWTAuth(manager, activeAdminVerifier{adminID: true}))
	NewProductImageHandler(usecase, 5<<20).RegisterAdminRoutes(admin, checker)

	unauthenticated := multipartUploadRequest(t, "/api/v1/admin/products/"+productID.String()+"/images", "image.png", []byte("\x89PNG\r\n\x1a\n"))
	unauthenticatedRecorder := httptest.NewRecorder()
	router.ServeHTTP(unauthenticatedRecorder, unauthenticated)
	if unauthenticatedRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", unauthenticatedRecorder.Code)
	}

	jwt, _, err := manager.Generate(adminID.String(), "admin@example.com")
	if err != nil {
		t.Fatal(err)
	}
	checker["products:edit"] = false
	forbidden := multipartUploadRequest(t, "/api/v1/admin/products/"+productID.String()+"/images", "image.png", []byte("\x89PNG\r\n\x1a\n"))
	forbidden.Header.Set("Authorization", "Bearer "+jwt)
	forbiddenRecorder := httptest.NewRecorder()
	router.ServeHTTP(forbiddenRecorder, forbidden)
	if forbiddenRecorder.Code != http.StatusForbidden {
		t.Fatalf("insufficient permission status = %d", forbiddenRecorder.Code)
	}

	checker["products:edit"] = true
	authorized := multipartUploadRequest(t, "/api/v1/admin/products/"+productID.String()+"/images", "image.png", []byte("\x89PNG\r\n\x1a\n"))
	authorized.Header.Set("Authorization", "Bearer "+jwt)
	authorizedRecorder := httptest.NewRecorder()
	router.ServeHTTP(authorizedRecorder, authorized)
	if authorizedRecorder.Code != http.StatusCreated {
		t.Fatalf("products:edit should allow upload: %d %s", authorizedRecorder.Code, authorizedRecorder.Body.String())
	}
}

func TestCategoryImageRouteRequiresCategoryEdit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	manager := token.NewManager("test-secret-with-more-than-16-characters", time.Hour)
	adminID, categoryID := uuid.New(), uuid.New()
	usecase := &fakeCategoryImageUsecase{result: &domain.ProductImageUploadResult{CategoryID: categoryID, ImageURL: "https://drive.google.com/image"}}
	checker := imagePermissionChecker{"categories:view": true}
	router := gin.New()
	admin := router.Group("/api/v1/admin", middleware.JWTAuth(manager, activeAdminVerifier{adminID: true}))
	NewCategoryImageHandler(usecase, 5<<20).RegisterAdminRoutes(admin, checker)
	jwt, _, err := manager.Generate(adminID.String(), "admin@example.com")
	if err != nil {
		t.Fatal(err)
	}
	request := multipartUploadRequest(t, "/api/v1/admin/categories/"+categoryID.String()+"/image", "image.png", []byte("\x89PNG\r\n\x1a\n"))
	request.Method = http.MethodPut
	request.Header.Set("Authorization", "Bearer "+jwt)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("categories:view must not allow replacing image: %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestUploadUsecaseErrorsAreNotExposedByHandler(t *testing.T) {
	usecase := &fakeProductImageUsecase{err: errors.New("private provider details")}
	productID := uuid.New()
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Params = gin.Params{{Key: "id", Value: productID.String()}}
	context.Request = multipartUploadRequest(t, "/products/"+productID.String()+"/images", "image.png", []byte("\x89PNG\r\n\x1a\n"))
	NewProductImageHandler(usecase, 5<<20).Upload(context)
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "private provider details") {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func multipartUploadRequest(t *testing.T, path, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, path, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}
