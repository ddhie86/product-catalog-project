package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type GDriveConfig struct {
	ClientID     string
	ClientSecret string
	RefreshToken string
	FolderID     string
	MaxBytes     int64
}

func LoadGDriveConfig() (GDriveConfig, error) {
	cfg := GDriveConfig{
		ClientID:     strings.TrimSpace(os.Getenv("GDRIVE_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("GDRIVE_CLIENT_SECRET")),
		RefreshToken: strings.TrimSpace(os.Getenv("GDRIVE_REFRESH_TOKEN")),
		FolderID:     strings.TrimSpace(os.Getenv("GDRIVE_FOLDER_ID")),
		MaxBytes:     5 << 20, // 5 MB
	}

	var missing []string
	if cfg.ClientID == "" {
		missing = append(missing, "GDRIVE_CLIENT_ID")
	}
	if cfg.ClientSecret == "" {
		missing = append(missing, "GDRIVE_CLIENT_SECRET")
	}
	if cfg.RefreshToken == "" {
		missing = append(missing, "GDRIVE_REFRESH_TOKEN")
	}
	if cfg.FolderID == "" {
		missing = append(missing, "GDRIVE_FOLDER_ID")
	}

	if len(missing) > 0 {
		return GDriveConfig{}, fmt.Errorf("%w: %s", errors.New("missing required env vars"), strings.Join(missing, ", "))
	}

	return cfg, nil
}