package storage

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

var (
	ErrImageTooLarge     = errors.New("ukuran gambar melebihi batas maksimum")
	ErrUnsupportedFormat = errors.New("format gambar tidak didukung")
)

type UploadedImage struct {
	FileID   string `json:"file_id"`
	Name     string `json:"name"`
	MimeType string `json:"mime_type"`
	ImageURL string `json:"image_url"`
}

type GDriveImageUploader struct {
	srv      *drive.Service
	folderID string
	maxBytes int64
}

func NewGDriveImageUploader(ctx context.Context, clientID, clientSecret, refreshToken, folderID string, maxBytes int64) (*GDriveImageUploader, error) {
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}

	oauthCfg := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint:     google.Endpoint,
		Scopes:       []string{drive.DriveFileScope},
	}

	tokenSource := oauthCfg.TokenSource(ctx, &oauth2.Token{
		RefreshToken: refreshToken,
	})

	srv, err := drive.NewService(ctx, option.WithTokenSource(tokenSource))
	if err != nil {
		return nil, fmt.Errorf("init google drive service: %w", err)
	}

	return &GDriveImageUploader{
		srv:      srv,
		folderID: folderID,
		maxBytes: maxBytes,
	}, nil
}

func (u *GDriveImageUploader) UploadProductImage(ctx context.Context, filename string, src io.Reader) (*UploadedImage, error) {
	uploadCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	// Baca hingga maxBytes + 1 byte untuk mendeteksi ukuran berlebih pada stream aktual
	limited := io.LimitReader(src, u.maxBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read image stream: %w", err)
	}
	if int64(len(raw)) > u.maxBytes {
		return nil, ErrImageTooLarge
	}

	mimeType, ext, err := detectAllowedImageType(raw)
	if err != nil {
		return nil, err
	}

	safeName := sanitizeBaseName(filename) + ext

	meta := &drive.File{
		Name:     safeName,
		MimeType: mimeType,
		Parents:  []string{u.folderID},
	}

	created, err := u.srv.Files.Create(meta).
		Media(bytes.NewReader(raw)).
		Context(uploadCtx).
		Fields("id, name, mimeType").
		Do()
	if err != nil {
		return nil, fmt.Errorf("upload to google drive: %w", err)
	}

	// Izinkan siapa pun yang punya link melihat file (untuk kebutuhan katalog produk publik)
	_, err = u.srv.Permissions.Create(created.Id, &drive.Permission{
		Type: "anyone",
		Role: "reader",
	}).Context(uploadCtx).Do()
	if err != nil {
		return nil, fmt.Errorf("set public reader permission: %w", err)
	}

	return &UploadedImage{
		FileID:   created.Id,
		Name:     created.Name,
		MimeType: created.MimeType,
		ImageURL: fmt.Sprintf("https://lh3.googleusercontent.com/d/%s", created.Id),
	}, nil
}

func detectAllowedImageType(data []byte) (mimeType string, ext string, err error) {
	// Cek signature WebP secara eksplisit (RIFF....WEBP)
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp", ".webp", nil
	}

	reader := bufio.NewReader(bytes.NewReader(data))
	peek, _ := reader.Peek(512)
	detected := strings.TrimSpace(strings.Split(http.DetectContentType(peek), ";")[0])

	switch detected {
	case "image/jpeg":
		return "image/jpeg", ".jpg", nil
	case "image/png":
		return "image/png", ".png", nil
	default:
		return "", "", fmt.Errorf("%w: %s", ErrUnsupportedFormat, detected)
	}
}

func sanitizeBaseName(name string) string {
	name = strings.TrimSpace(name)
	if idx := strings.LastIndex(name, "."); idx > 0 {
		name = name[:idx]
	}
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "product-image"
	}
	return res
}