// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
package googledrive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"

	"github.com/dedysetiawan/product-catalog-project/internal/config"
	"github.com/dedysetiawan/product-catalog-project/internal/modules/product/domain"
)

const (
	productImagesFolderName = "product-images"
	productsFolderName      = "products"
	categoriesFolderName    = "categories"
)

type driveAPI interface {
	findFolder(ctx context.Context, parentID, name string) (string, error)
	createFolder(ctx context.Context, parentID, name string) (string, error)
	uploadFile(ctx context.Context, parentID, name, contentType string, content io.Reader) (id, storedName string, err error)
	makePublic(ctx context.Context, fileID string) error
	deleteFile(ctx context.Context, fileID string) error
}

type imageStorage struct {
	api          driveAPI
	rootFolderID string
	publicImages bool

	mu      sync.Mutex
	folders map[string]string
}

func NewGoogleDriveStorage(ctx context.Context, cfg config.GoogleDriveConfig) (domain.ProductImageStorage, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	oauthConfig := &oauth2.Config{
		ClientID:     cfg.OAuthClientID,
		ClientSecret: cfg.OAuthClientSecret,
		Endpoint:     google.Endpoint,
		Scopes:       []string{drive.DriveFileScope},
	}
	token := &oauth2.Token{RefreshToken: cfg.RefreshToken}
	client := oauthConfig.Client(ctx, token)
	service, err := drive.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("initialize Google Drive client: %w", err)
	}
	return newImageStorage(&googleDriveAPI{service: service}, cfg.RootFolderID, cfg.PublicImages), nil
}

func newImageStorage(api driveAPI, rootFolderID string, publicImages bool) *imageStorage {
	return &imageStorage{
		api:          api,
		rootFolderID: rootFolderID,
		publicImages: publicImages,
		folders:      make(map[string]string),
	}
}

func (s *imageStorage) UploadProductImage(ctx context.Context, productID uuid.UUID, content io.Reader, contentType, extension string) (domain.ProductImageUploadResult, error) {
	productsFolder, err := s.getOrCreateFolder(ctx, s.rootFolderID, productImagesFolderName)
	if err != nil {
		return domain.ProductImageUploadResult{}, err
	}
	productsFolder, err = s.getOrCreateFolder(ctx, productsFolder, productsFolderName)
	if err != nil {
		return domain.ProductImageUploadResult{}, err
	}
	folderID, err := s.getOrCreateFolder(ctx, productsFolder, productID.String())
	if err != nil {
		return domain.ProductImageUploadResult{}, err
	}
	return s.upload(ctx, folderID, uuid.NewString()+extension, content, contentType, extension)
}

func (s *imageStorage) UploadCategoryImage(ctx context.Context, categoryID uuid.UUID, content io.Reader, contentType, extension string) (domain.ProductImageUploadResult, error) {
	imageFolder, err := s.getOrCreateFolder(ctx, s.rootFolderID, productImagesFolderName)
	if err != nil {
		return domain.ProductImageUploadResult{}, err
	}
	folderID, err := s.getOrCreateFolder(ctx, imageFolder, categoriesFolderName)
	if err != nil {
		return domain.ProductImageUploadResult{}, err
	}
	return s.upload(ctx, folderID, categoryID.String()+"-"+uuid.NewString()+extension, content, contentType, extension)
}

func (s *imageStorage) upload(ctx context.Context, folderID, name string, content io.Reader, contentType, extension string) (domain.ProductImageUploadResult, error) {
	expectedType, ok := imageTypeForExtension(extension)
	if !ok || expectedType != contentType {
		return domain.ProductImageUploadResult{}, errors.New("unsupported image type")
	}
	fileID, storedName, err := s.api.uploadFile(ctx, folderID, name, contentType, content)
	if err != nil {
		return domain.ProductImageUploadResult{}, fmt.Errorf("upload image: %w", err)
	}
	if fileID == "" {
		return domain.ProductImageUploadResult{}, errors.New("Google Drive returned an empty file ID")
	}
	result := domain.ProductImageUploadResult{
		ImageURL: driveImageURL(fileID),
		FileID:   fileID,
		Name:     storedName,
	}
	if result.Name == "" {
		result.Name = name
	}
	if s.publicImages {
		if err := s.api.makePublic(ctx, fileID); err != nil {
			_ = s.api.deleteFile(ctx, fileID)
			return result, fmt.Errorf("make image public: %w", err)
		}
	}
	return result, nil
}

func (s *imageStorage) Delete(ctx context.Context, fileID string) error {
	if strings.TrimSpace(fileID) == "" {
		return errors.New("empty Google Drive file ID")
	}
	return s.api.deleteFile(ctx, fileID)
}

func (s *imageStorage) getOrCreateFolder(ctx context.Context, parentID, name string) (string, error) {
	cacheKey := parentID + "/" + name
	s.mu.Lock()
	defer s.mu.Unlock()
	if id := s.folders[cacheKey]; id != "" {
		return id, nil
	}
	id, err := s.api.findFolder(ctx, parentID, name)
	if err != nil {
		return "", fmt.Errorf("find Drive folder: %w", err)
	}
	if id == "" {
		id, err = s.api.createFolder(ctx, parentID, name)
		if err != nil {
			return "", fmt.Errorf("create Drive folder: %w", err)
		}
	}
	if id == "" {
		return "", errors.New("Google Drive returned an empty folder ID")
	}
	s.folders[cacheKey] = id
	return id, nil
}

func driveImageURL(fileID string) string {
	return "https://drive.google.com/uc?" + url.Values{
		"export": {"view"},
		"id":     {fileID},
	}.Encode()
}

type googleDriveAPI struct {
	service *drive.Service
}

func (a *googleDriveAPI) findFolder(ctx context.Context, parentID, name string) (string, error) {
	query := fmt.Sprintf(
		"'%s' in parents and name = '%s' and mimeType = '%s' and trashed = false",
		escapeQueryValue(parentID),
		escapeQueryValue(name),
		"application/vnd.google-apps.folder",
	)
	files, err := a.service.Files.List().
		Q(query).
		Spaces("drive").
		PageSize(1).
		Fields("files(id,name)").
		Context(ctx).
		Do()
	if err != nil {
		return "", err
	}
	if len(files.Files) == 0 {
		return "", nil
	}
	return files.Files[0].Id, nil
}

func (a *googleDriveAPI) createFolder(ctx context.Context, parentID, name string) (string, error) {
	folder, err := a.service.Files.Create(&drive.File{
		Name:     name,
		MimeType: "application/vnd.google-apps.folder",
		Parents:  []string{parentID},
	}).Fields("id").Context(ctx).Do()
	if err != nil {
		return "", err
	}
	return folder.Id, nil
}

func (a *googleDriveAPI) uploadFile(ctx context.Context, parentID, name, contentType string, content io.Reader) (string, string, error) {
	file, err := a.service.Files.Create(&drive.File{
		Name:     name,
		MimeType: contentType,
		Parents:  []string{parentID},
	}).Media(content, googleapi.ContentType(contentType)).Fields("id,name").Context(ctx).Do()
	if err != nil {
		return "", "", err
	}
	return file.Id, file.Name, nil
}

func (a *googleDriveAPI) makePublic(ctx context.Context, fileID string) error {
	_, err := a.service.Permissions.Create(fileID, &drive.Permission{
		Type: "anyone",
		Role: "reader",
	}).Fields("id").Context(ctx).Do()
	return err
}

func (a *googleDriveAPI) deleteFile(ctx context.Context, fileID string) error {
	err := a.service.Files.Delete(fileID).Context(ctx).Do()
	var apiErr *googleapi.Error
	if errors.As(err, &apiErr) && apiErr.Code == http.StatusNotFound {
		return nil
	}
	return err
}

func escapeQueryValue(value string) string {
	return strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value)
}

func imageTypeForExtension(extension string) (string, bool) {
	switch strings.ToLower(extension) {
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	case ".png":
		return "image/png", true
	case ".webp":
		return "image/webp", true
	default:
		return "", false
	}
}
