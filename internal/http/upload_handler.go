package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"your-module/internal/storage"
)

func ProductImageUploadHandler(uploader *storage.GDriveImageUploader, maxBytes int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxBytes+4096)

		file, header, err := r.FormFile("image")
		if err != nil {
			http.Error(w, "file gambar tidak valid atau melebihi batas ukuran", http.StatusBadRequest)
			return
		}
		defer file.Close()

		result, err := uploader.UploadProductImage(r.Context(), header.Filename, file)
		if err != nil {
			switch {
			case errors.Is(err, storage.ErrUnsupportedFormat):
				http.Error(w, err.Error(), http.StatusBadRequest)
			case errors.Is(err, storage.ErrImageTooLarge):
				http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
			default:
				http.Error(w, "gagal mengunggah gambar ke Google Drive", http.StatusInternalServerError)
			}
			return
		}

		// Nilai result.ImageURL siap disimpan ke kolom products.image_url
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}