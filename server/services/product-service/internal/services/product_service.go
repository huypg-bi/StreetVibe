package services

import (
	"errors"

	"streetvibe/product-service/internal/models"
	"streetvibe/product-service/internal/repositories"

	"github.com/google/uuid"
)

var ErrProductNotFound = errors.New("product not found")

type ProductPaginationResult struct {
	Items      []models.Product `json:"items"`
	Total      int64            `json:"total"`
	Page       int              `json:"page"`
	Limit      int              `json:"limit"`
	TotalPages int              `json:"total_pages"`
}

type ProductService interface {
	GetProducts(filter repositories.ProductFilter) (*ProductPaginationResult, error)
	GetApprovedBrands() ([]string, error)
	GetProductByID(id string) (*models.Product, error)
	GetFeaturedProducts(limit int) ([]models.Product, error)
	GetBestSellers(categorySlug string, limit int) ([]models.Product, error)
}

type productService struct {
	repo repositories.ProductRepository
}

func NewProductService(repo repositories.ProductRepository) ProductService {
	return &productService{repo: repo}
}

func (s *productService) GetProducts(f repositories.ProductFilter) (*ProductPaginationResult, error) {
	items, total, err := s.repo.FindAll(f)
	if err != nil {
		return nil, err
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 12
	}
	page := f.Page
	if page <= 0 {
		page = 1
	}

	totalPages := int((total + int64(limit) - 1) / int64(limit))

	return &ProductPaginationResult{
		Items:      items,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

func (s *productService) GetApprovedBrands() ([]string, error) {
	return s.repo.FindApprovedBrands()
}

func (s *productService) GetProductByID(idStr string) (*models.Product, error) {
	uid, err := uuid.Parse(idStr)
	if err != nil {
		return nil, errors.New("invalid product id format")
	}
	product, err := s.repo.FindByID(uid)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, ErrProductNotFound
	}
	return product, nil
}

func (s *productService) GetFeaturedProducts(limit int) ([]models.Product, error) {
	return s.repo.FindFeatured(limit)
}

func (s *productService) GetBestSellers(categorySlug string, limit int) ([]models.Product, error) {
	return s.repo.FindBestSellers(categorySlug, limit)
}
