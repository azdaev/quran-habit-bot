package prayer

import (
	"github.com/azdaev/quran-habit-bot/internal/clients/geocoding"
	"github.com/sirupsen/logrus"
)

type Service struct {
	geocodingClient *geocoding.Client
	log             *logrus.Logger
}

func NewService(
	geocodingClient *geocoding.Client,
	log *logrus.Logger,
) *Service {
	return &Service{
		geocodingClient: geocodingClient,
		log:             log,
	}
}

func (s *Service) ValidateCity(city string) error {
	_, err := s.geocodingClient.GetCoordinates(city)
	return err
}
