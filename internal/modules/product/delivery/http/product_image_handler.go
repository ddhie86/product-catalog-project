// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
package http

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/dedysetiawan/product-catalog-project/internal/modules/product/domain"
	"github.com/dedysetiawan/product-catalog-project/pkg/apperror"
	"github.com/dedysetiawan/product-catalog-project/pkg/middleware"
	"github.com/dedysetiawan/product-catalog-project/pkg/response"
)

const multipartOverheadBytes int64 = 64 << 10

type ProductImageHandler struct {
	uc             domain.ProductImageUsecase
	maxUploadBytes int64
}

func NewProductImageHandler(uc domain.ProductImageUsecase, maxUploadBytes int64) *ProductImageHandler {
	return &ProductImageHandler{uc: uc, maxUploadBytes: maxUploadBytes}
}

func (h *ProductImageHandler) RegisterAdminRoutes(rg *gin.RouterGroup, permissions middleware.PermissionChecker) {
	products := rg.Group("/products/:id/images")
	products.GET("", middleware.RequirePermission(permissions, "products:view"), h.List)
	products.POST("", middleware.RequirePermission(permissions, "products:edit"), h.Upload)
	products.PATCH("/reorder", middleware.RequirePermission(permissions, "products:edit"), h.Reorder)
	products.PATCH("/:imageId/main", middleware.RequirePermission(permissions, "products:edit"), h.SetMain)
	products.DELETE("/:imageId", middleware.RequirePermission(permissions, "products:edit"), h.Delete)
}

func (h *ProductImageHandler) List(c *gin.Context) {
	productID, ok := parsePathUUID(c, "id", "invalid product id")
	if !ok {
		return
	}
	images, err := h.uc.ListProductImages(c.Request.Context(), productID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, images)
}

func (h *ProductImageHandler) Upload(c *gin.Context) {
	productID, ok := parsePathUUID(c, "id", "invalid product id")
	if !ok {
		return
	}
	file, contentType, extension, cleanup, err := parseImageUpload(c, h.maxUploadBytes)
	if err != nil {
		response.Error(c, err)
		return
	}
	defer cleanup()
	image, err := h.uc.UploadProductImage(
		c.Request.Context(), productID, io.LimitReader(file, h.maxUploadBytes+1), contentType, extension,
	)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, image)
}

func (h *ProductImageHandler) SetMain(c *gin.Context) {
	productID, ok := parsePathUUID(c, "id", "invalid product id")
	if !ok {
		return
	}
	imageID, ok := parsePathUUID(c, "imageId", "invalid product image id")
	if !ok {
		return
	}
	if err := h.uc.SetProductImageMain(c.Request.Context(), productID, imageID); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

func (h *ProductImageHandler) Reorder(c *gin.Context) {
	productID, ok := parsePathUUID(c, "id", "invalid product id")
	if !ok {
		return
	}
	var req struct {
		ImageIDs []uuid.UUID `json:"image_ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperror.BadRequest("image_ids must be an array of image IDs"))
		return
	}
	if err := h.uc.ReorderProductImages(c.Request.Context(), productID, req.ImageIDs); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

func (h *ProductImageHandler) Delete(c *gin.Context) {
	productID, ok := parsePathUUID(c, "id", "invalid product id")
	if !ok {
		return
	}
	imageID, ok := parsePathUUID(c, "imageId", "invalid product image id")
	if !ok {
		return
	}
	if err := h.uc.DeleteProductImage(c.Request.Context(), productID, imageID); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

type CategoryImageHandler struct {
	uc             domain.CategoryImageUsecase
	maxUploadBytes int64
}

func NewCategoryImageHandler(uc domain.CategoryImageUsecase, maxUploadBytes int64) *CategoryImageHandler {
	return &CategoryImageHandler{uc: uc, maxUploadBytes: maxUploadBytes}
}

func (h *CategoryImageHandler) RegisterAdminRoutes(rg *gin.RouterGroup, permissions middleware.PermissionChecker) {
	categories := rg.Group("/categories/:id/image")
	categories.PUT("", middleware.RequirePermission(permissions, "categories:edit"), h.Upload)
	categories.DELETE("", middleware.RequirePermission(permissions, "categories:edit"), h.Delete)
}

func (h *CategoryImageHandler) Upload(c *gin.Context) {
	categoryID, ok := parsePathUUID(c, "id", "invalid category id")
	if !ok {
		return
	}
	file, contentType, extension, cleanup, err := parseImageUpload(c, h.maxUploadBytes)
	if err != nil {
		response.Error(c, err)
		return
	}
	defer cleanup()
	category, err := h.uc.UploadCategoryImage(
		c.Request.Context(), categoryID, io.LimitReader(file, h.maxUploadBytes+1), contentType, extension,
	)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, category)
}

func (h *CategoryImageHandler) Delete(c *gin.Context) {
	categoryID, ok := parsePathUUID(c, "id", "invalid category id")
	if !ok {
		return
	}
	if err := h.uc.DeleteCategoryImage(c.Request.Context(), categoryID); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

func parseImageUpload(c *gin.Context, maxUploadBytes int64) (multipart.File, string, string, func(), error) {
	if maxUploadBytes <= 0 {
		return nil, "", "", nil, apperror.Internal(errors.New("invalid image upload size configuration"))
	}
	contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || contentType != "multipart/form-data" {
		return nil, "", "", nil, apperror.BadRequest("request must use multipart/form-data")
	}
	bodyLimit := maxUploadBytes + multipartOverheadBytes
	if c.Request.ContentLength > bodyLimit {
		return nil, "", "", nil, imageTooLarge()
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, bodyLimit)
	if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
		if c.Request.MultipartForm != nil {
			_ = c.Request.MultipartForm.RemoveAll()
		}
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			return nil, "", "", nil, imageTooLarge()
		}
		return nil, "", "", nil, apperror.BadRequest("invalid multipart upload")
	}
	form := c.Request.MultipartForm
	if form == nil {
		return nil, "", "", nil, apperror.BadRequest("provide exactly one file in the 'file' field")
	}
	cleanupForm := func() { _ = form.RemoveAll() }
	if len(form.File) != 1 || len(form.File["file"]) != 1 || len(form.Value) != 0 {
		cleanupForm()
		return nil, "", "", nil, apperror.BadRequest("provide exactly one file in the 'file' field")
	}
	header := form.File["file"][0]
	if header.Size > maxUploadBytes {
		cleanupForm()
		return nil, "", "", nil, imageTooLarge()
	}
	extension := strings.ToLower(filepath.Ext(header.Filename))
	if !extensionMatchesImageType(extension) {
		cleanupForm()
		return nil, "", "", nil, unsupportedImageError()
	}
	file, err := header.Open()
	if err != nil {
		cleanupForm()
		return nil, "", "", nil, apperror.BadRequest("unable to read uploaded image")
	}
	sample := make([]byte, 512)
	n, err := io.ReadFull(file, sample)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		_ = file.Close()
		cleanupForm()
		return nil, "", "", nil, apperror.BadRequest("unable to read uploaded image")
	}
	detectedType, detectedExtension, ok := detectImageType(sample[:n])
	if !ok || !extensionsMatch(extension, detectedExtension) {
		_ = file.Close()
		cleanupForm()
		return nil, "", "", nil, unsupportedImageError()
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		_ = file.Close()
		cleanupForm()
		return nil, "", "", nil, apperror.BadRequest("unable to read uploaded image")
	}
	cleanup := func() {
		_ = file.Close()
		cleanupForm()
	}
	return file, detectedType, detectedExtension, cleanup, nil
}

func parsePathUUID(c *gin.Context, param, message string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(param))
	if err != nil {
		response.Error(c, apperror.BadRequest(message))
		return uuid.Nil, false
	}
	return id, true
}

func imageTooLarge() error {
	return apperror.New("PAYLOAD_TOO_LARGE", "image exceeds the maximum upload size", http.StatusRequestEntityTooLarge)
}

func unsupportedImageError() error {
	return apperror.New("UNSUPPORTED_IMAGE", "only JPEG, PNG, and WebP images are supported", http.StatusUnsupportedMediaType)
}

func extensionMatchesImageType(extension string) bool {
	return extension == ".jpg" || extension == ".jpeg" || extension == ".jfif" || extension == ".png" || extension == ".webp"
}

func extensionsMatch(submitted, detected string) bool {
	if detected == ".jpg" {
		return submitted == ".jpg" || submitted == ".jpeg" || submitted == ".jfif"
	}
	return submitted == detected
}

func detectImageType(content []byte) (string, string, bool) {
	switch {
	case len(content) >= 3 && content[0] == 0xff && content[1] == 0xd8 && content[2] == 0xff:
		return "image/jpeg", ".jpg", true
	case len(content) >= 8 && string(content[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png", ".png", true
	case len(content) >= 12 && string(content[:4]) == "RIFF" && string(content[8:12]) == "WEBP":
		return "image/webp", ".webp", true
	default:
		return "", "", false
	}
}
