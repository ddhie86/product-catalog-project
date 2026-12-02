package storage

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestDetectAllowedImageType(t *testing.T) {
	// Signature minimal PNG (8 byte header)
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	mime, ext, err := detectAllowedImageType(pngBytes)
	if err != nil {
		t.Fatalf("expected valid png, got error: %v", err)
	}
	if mime != "image/png" || ext != ".png" {
		t.Fatalf("unexpected mime/ext: %s / %s", mime, ext)
	}

	// Signature minimal JPEG (SOI + APP0)
	jpegBytes := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	mime, ext, err = detectAllowedImageType(jpegBytes)
	if err != nil {
		t.Fatalf("expected valid jpeg, got error: %v", err)
	}
	if mime != "image/jpeg" || ext != ".jpg" {
		t.Fatalf("unexpected mime/ext: %s / %s", mime, ext)
	}

	// Signature WebP (RIFF....WEBP)
	webpBytes := []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P'}
	mime, ext, err = detectAllowedImageType(webpBytes)
	if err != nil {
		t.Fatalf("expected valid webp, got error: %v", err)
	}
	if mime != "image/webp" || ext != ".webp" {
		t.Fatalf("unexpected mime/ext: %s / %s", mime, ext)
	}

	// File teks/bukan gambar harus ditolak
	_, _, err = detectAllowedImageType([]byte("<html><script>alert(1)</script></html>"))
	if !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("expected ErrUnsupportedFormat, got: %v", err)
	}
}

func TestUploadProductImage_ExceedsMaxBytes(t *testing.T) {
	uploader := &GDriveImageUploader{
		maxBytes: 10, // batas 10 byte untuk uji cepat
	}

	oversized := bytes.Repeat([]byte("a"), 11)
	_, err := uploader.UploadProductImage(context.Background(), "test.png", bytes.NewReader(oversized))
	if !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("expected ErrImageTooLarge, got: %v", err)
	}
}