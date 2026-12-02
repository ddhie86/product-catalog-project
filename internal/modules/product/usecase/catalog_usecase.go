// Copyright (c) 2026 Dedy Setiawan. All rights reserved.
package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/dedysetiawan/product-catalog-project/internal/modules/product/domain"
)

type catalogUsecase struct {
	repo      domain.ProductRepository
	imageRepo domain.ProductImageRepository
}

func NewCatalogUsecase(repo domain.ProductRepository, imageRepo ...domain.ProductImageRepository) domain.CatalogUsecase {
	uc := &catalogUsecase{repo: repo}
	if len(imageRepo) > 0 {
		uc.imageRepo = imageRepo[0]
	}
	return uc
}

// FetchCatalog mengambil produk aktif dengan search, filter kategori, sorting & pagination.
func (u *catalogUsecase) FetchCatalog(ctx context.Context, f domain.CatalogFilter) ([]domain.Product, int, error) {
	f.Search = strings.TrimSpace(f.Search)
	f.Page, f.Limit = domain.NormalizePage(f.Page, f.Limit)
	return u.repo.FetchCatalog(ctx, f)
}

func (u *catalogUsecase) GetProductDetail(ctx context.Context, id uuid.UUID) (*domain.Product, error) {
	product, err := u.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if u.imageRepo != nil {
		product.Images, err = u.imageRepo.ListProductImages(ctx, id)
		if err != nil {
			return nil, err
		}
	}
	return product, nil
}

func (u *catalogUsecase) ListCategories(ctx context.Context) ([]domain.Category, error) {
	return u.repo.ListCategories(ctx)
}
