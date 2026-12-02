// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
package googledrive

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type fakeDriveAPI struct {
	folders      map[string]string
	created      []string
	parents      []string
	uploadNames  []string
	uploadedData [][]byte
	publicIDs    []string
	deletedIDs   []string
	uploadErr    error
	publicErr    error
	deleteErr    error
}

func (a *fakeDriveAPI) findFolder(_ context.Context, parentID, name string) (string, error) {
	return a.folders[parentID+"/"+name], nil
}

func (a *fakeDriveAPI) createFolder(_ context.Context, parentID, name string) (string, error) {
	id := "folder-" + name
	a.folders[parentID+"/"+name] = id
	a.created = append(a.created, name)
	a.parents = append(a.parents, parentID)
	return id, nil
}

func (a *fakeDriveAPI) uploadFile(_ context.Context, parentID, name, _ string, content io.Reader) (string, string, error) {
	if a.uploadErr != nil {
		return "", "", a.uploadErr
	}
	data, err := io.ReadAll(content)
	if err != nil {
		return "", "", err
	}
	a.parents = append(a.parents, parentID)
	a.uploadNames = append(a.uploadNames, name)
	a.uploadedData = append(a.uploadedData, data)
	return "file-id", name, nil
}

func (a *fakeDriveAPI) makePublic(_ context.Context, fileID string) error {
	a.publicIDs = append(a.publicIDs, fileID)
	return a.publicErr
}

func (a *fakeDriveAPI) deleteFile(_ context.Context, fileID string) error {
	a.deletedIDs = append(a.deletedIDs, fileID)
	return a.deleteErr
}

func TestUploadProductCreatesScopedFoldersOnceAndMakesImagePublic(t *testing.T) {
	api := &fakeDriveAPI{folders: make(map[string]string)}
	storage := newImageStorage(api, "project-root-id", true)
	productID := uuid.New()
	content := []byte("png bytes")

	result, err := storage.UploadProductImage(context.Background(), productID, bytes.NewReader(content), "image/png", ".png")
	if err != nil {
		t.Fatalf("UploadProductImage() error = %v", err)
	}
	if result.ImageURL != "https://drive.google.com/uc?export=view&id=file-id" || result.FileID != "file-id" {
		t.Fatalf("result = %#v", result)
	}
	wantFolders := []string{"product-images", "products", productID.String()}
	if len(api.created) != len(wantFolders) {
		t.Fatalf("created folders = %v", api.created)
	}
	for i := range wantFolders {
		if api.created[i] != wantFolders[i] {
			t.Fatalf("created folders = %v", api.created)
		}
	}
	if api.parents[0] != "project-root-id" || api.parents[1] != "folder-product-images" ||
		api.parents[2] != "folder-products" || api.parents[3] != "folder-"+productID.String() {
		t.Fatalf("Drive parent folders = %v", api.parents)
	}
	if _, err := uuid.Parse(strings.TrimSuffix(api.uploadNames[0], ".png")); err != nil {
		t.Fatalf("unsafe generated filename %q", api.uploadNames[0])
	}
	if string(api.uploadedData[0]) != string(content) || len(api.publicIDs) != 1 || api.publicIDs[0] != "file-id" {
		t.Fatalf("upload/public state = %#v", api)
	}
	if _, err := storage.UploadProductImage(context.Background(), productID, bytes.NewReader(content), "image/png", ".png"); err != nil {
		t.Fatalf("second upload error = %v", err)
	}
	if len(api.created) != len(wantFolders) {
		t.Fatalf("folder IDs were not cached: %v", api.created)
	}
}

func TestUploadCategoryUsesCategoryFolderAndSafeFilename(t *testing.T) {
	api := &fakeDriveAPI{folders: make(map[string]string)}
	storage := newImageStorage(api, "project-root-id", false)
	categoryID := uuid.New()
	result, err := storage.UploadCategoryImage(context.Background(), categoryID, bytes.NewReader([]byte("webp")), "image/webp", ".webp")
	if err != nil {
		t.Fatalf("UploadCategoryImage() error = %v", err)
	}
	if result.ImageURL == "" || len(api.created) != 2 || api.created[1] != categoriesFolderName {
		t.Fatalf("category upload state = result %#v folders %v", result, api.created)
	}
	if !strings.HasPrefix(api.uploadNames[0], categoryID.String()+"-") || !strings.HasSuffix(api.uploadNames[0], ".webp") {
		t.Fatalf("category filename = %q", api.uploadNames[0])
	}
}

func TestUploadErrorsDoNotReturnSuccessAndPublicFailureAttemptsDelete(t *testing.T) {
	t.Run("upload error", func(t *testing.T) {
		api := &fakeDriveAPI{folders: make(map[string]string), uploadErr: errors.New("private provider response")}
		storage := newImageStorage(api, "project-root-id", false)
		result, err := storage.UploadProductImage(context.Background(), uuid.New(), bytes.NewReader([]byte("image")), "image/png", ".png")
		if err == nil || result.FileID != "" || result.ImageURL != "" {
			t.Fatalf("result=%#v error=%v", result, err)
		}
	})
	t.Run("public permission failure", func(t *testing.T) {
		api := &fakeDriveAPI{folders: make(map[string]string), publicErr: errors.New("sharing disabled")}
		storage := newImageStorage(api, "project-root-id", true)
		result, err := storage.UploadCategoryImage(context.Background(), uuid.New(), bytes.NewReader([]byte("image")), "image/png", ".png")
		if err == nil || result.FileID != "file-id" || len(api.deletedIDs) != 1 {
			t.Fatalf("result=%#v error=%v deleted=%v", result, err, api.deletedIDs)
		}
	})
}

func TestDeleteUsesDriveFileID(t *testing.T) {
	api := &fakeDriveAPI{folders: make(map[string]string)}
	storage := newImageStorage(api, "project-root-id", false)
	if err := storage.Delete(context.Background(), "drive-file-id"); err != nil {
		t.Fatal(err)
	}
	if len(api.deletedIDs) != 1 || api.deletedIDs[0] != "drive-file-id" {
		t.Fatalf("deleted files = %v", api.deletedIDs)
	}
	if err := storage.Delete(context.Background(), ""); err == nil {
		t.Fatal("expected empty file ID to be rejected")
	}
}
