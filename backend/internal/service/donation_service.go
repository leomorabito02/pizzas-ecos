package service

import (
	"context"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/repository"
)

type donationService struct {
	donationRepo repository.DonationRepository
}

// NewDonationService constructs a DonationService.
func NewDonationService(donationRepo repository.DonationRepository) DonationService {
	return &donationService{donationRepo: donationRepo}
}

func (s *donationService) CreateDonation(ctx context.Context, req *domain.CreateDonationRequest) (int, error) {
	return s.donationRepo.Create(ctx, req)
}

func (s *donationService) ListDonations(ctx context.Context, limit, offset int) ([]domain.Donacion, error) {
	return s.donationRepo.List(ctx, limit, offset)
}

func (s *donationService) DeleteDonation(ctx context.Context, id int) error {
	return s.donationRepo.Delete(ctx, id)
}
