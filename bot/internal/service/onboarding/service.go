package onboarding

import "sync"

// Step represents the current onboarding step for a user.
type Step int

const (
	StepLanguage Step = iota // Waiting for language selection (inline buttons)
	StepCity                 // Waiting for city selection (inline buttons)
	StepCityText             // Waiting for city name free text input
	StepPage                 // Waiting for starting page free text input
)

// State holds the in-progress onboarding data for a user.
type State struct {
	Step     Step
	Language string
	City     string
}

// Service manages onboarding state in memory.
// If the bot restarts mid-onboarding, the user simply does /start again.
type Service struct {
	mu     sync.RWMutex
	states map[int64]*State
}

func NewService() *Service {
	return &Service{
		states: make(map[int64]*State),
	}
}

// Start begins onboarding for a user (or restarts it).
func (s *Service) Start(userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.states[userID] = &State{Step: StepLanguage}
}

// GetState returns the onboarding state for a user, or nil if not onboarding.
func (s *Service) GetState(userID int64) *State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.states[userID]
}

// IsOnboarding returns true if the user is currently in the onboarding flow.
func (s *Service) IsOnboarding(userID int64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.states[userID]
	return ok
}

// SetStep updates the current step.
func (s *Service) SetStep(userID int64, step Step) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if state, ok := s.states[userID]; ok {
		state.Step = step
	}
}

// SetLanguage stores the chosen language.
func (s *Service) SetLanguage(userID int64, language string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if state, ok := s.states[userID]; ok {
		state.Language = language
	}
}

// SetCity stores the chosen city.
func (s *Service) SetCity(userID int64, city string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if state, ok := s.states[userID]; ok {
		state.City = city
	}
}

// Complete removes the user from the onboarding flow.
func (s *Service) Complete(userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.states, userID)
}
