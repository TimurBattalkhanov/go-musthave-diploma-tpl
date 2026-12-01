package service

import (
	"context"
	"errors"

	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/models"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/utils"
)

var ErrInvalidOrderNumber = errors.New("invalid order number")

type OrderStore interface {
	CreateOrder(ctx context.Context, login, number string) error
	GetOrdersByLogin(ctx context.Context, login string) ([]models.Order, error)
}

type OrderService struct {
	store OrderStore
}

func NewOrderService(store OrderStore) *OrderService {
	return &OrderService{store: store}
}

func (s *OrderService) CreateOrder(ctx context.Context, login, number string) error {
	if !utils.ValidLuhn(number) {
		return ErrInvalidOrderNumber
	}
	return s.store.CreateOrder(ctx, login, number)
}

func (s *OrderService) GetOrdersByLogin(ctx context.Context, login string) ([]models.Order, error) {
	return s.store.GetOrdersByLogin(ctx, login)
}
