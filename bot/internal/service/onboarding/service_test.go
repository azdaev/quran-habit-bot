package onboarding

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStart_InitialisesAtLanguageStep(t *testing.T) {
	svc := NewService()
	svc.Start(1)

	state := svc.GetState(1)
	require.NotNil(t, state)
	assert.Equal(t, StepLanguage, state.Step)
	assert.True(t, svc.IsOnboarding(1))
}

func TestStart_RestartResetsState(t *testing.T) {
	svc := NewService()
	svc.Start(1)
	svc.SetLanguage(1, "ru")
	svc.SetStep(1, StepCity)

	svc.Start(1) // restart

	state := svc.GetState(1)
	require.NotNil(t, state)
	assert.Equal(t, StepLanguage, state.Step, "restart should reset to language step")
	assert.Empty(t, state.Language, "restart should clear language")
}

func TestGetState_UnknownUserReturnsNil(t *testing.T) {
	svc := NewService()
	assert.Nil(t, svc.GetState(999))
	assert.False(t, svc.IsOnboarding(999))
}

func TestSetStep_AdvancesStep(t *testing.T) {
	svc := NewService()
	svc.Start(1)

	svc.SetStep(1, StepCity)
	assert.Equal(t, StepCity, svc.GetState(1).Step)

	svc.SetStep(1, StepCityText)
	assert.Equal(t, StepCityText, svc.GetState(1).Step)

	svc.SetStep(1, StepPage)
	assert.Equal(t, StepPage, svc.GetState(1).Step)
}

func TestSetStep_NoOpForUnknownUser(t *testing.T) {
	svc := NewService()
	// Should not panic for a user not in onboarding
	svc.SetStep(999, StepCity)
}

func TestSetLanguage_StoresLanguage(t *testing.T) {
	svc := NewService()
	svc.Start(1)
	svc.SetLanguage(1, "en")

	assert.Equal(t, "en", svc.GetState(1).Language)
}

func TestSetLanguage_NoOpForUnknownUser(t *testing.T) {
	svc := NewService()
	svc.SetLanguage(999, "ru") // must not panic
}

func TestSetCity_StoresCity(t *testing.T) {
	svc := NewService()
	svc.Start(1)
	svc.SetCity(1, "Moscow")

	assert.Equal(t, "Moscow", svc.GetState(1).City)
}

func TestComplete_RemovesFromOnboarding(t *testing.T) {
	svc := NewService()
	svc.Start(1)
	require.True(t, svc.IsOnboarding(1))

	svc.Complete(1)

	assert.False(t, svc.IsOnboarding(1))
	assert.Nil(t, svc.GetState(1))
}

func TestComplete_NoOpForUnknownUser(t *testing.T) {
	svc := NewService()
	svc.Complete(999) // must not panic
}

func TestFullFlow(t *testing.T) {
	svc := NewService()
	svc.Start(42)

	assert.Equal(t, StepLanguage, svc.GetState(42).Step)

	svc.SetLanguage(42, "uz")
	svc.SetStep(42, StepCity)
	assert.Equal(t, StepCity, svc.GetState(42).Step)
	assert.Equal(t, "uz", svc.GetState(42).Language)

	svc.SetCity(42, "Tashkent")
	svc.SetStep(42, StepPage)
	assert.Equal(t, "Tashkent", svc.GetState(42).City)
	assert.Equal(t, StepPage, svc.GetState(42).Step)

	svc.Complete(42)
	assert.False(t, svc.IsOnboarding(42))
}

func TestMultipleUsersIndependent(t *testing.T) {
	svc := NewService()
	svc.Start(1)
	svc.Start(2)

	svc.SetLanguage(1, "ru")
	svc.SetLanguage(2, "en")
	svc.SetStep(1, StepCity)

	assert.Equal(t, StepCity, svc.GetState(1).Step)
	assert.Equal(t, StepLanguage, svc.GetState(2).Step)
	assert.Equal(t, "ru", svc.GetState(1).Language)
	assert.Equal(t, "en", svc.GetState(2).Language)

	svc.Complete(1)
	assert.False(t, svc.IsOnboarding(1))
	assert.True(t, svc.IsOnboarding(2))
}

func TestConcurrentAccess(t *testing.T) {
	svc := NewService()
	const n = 100
	var wg sync.WaitGroup
	wg.Add(n * 2)

	for i := 0; i < n; i++ {
		uid := int64(i)
		go func() {
			defer wg.Done()
			svc.Start(uid)
			svc.SetLanguage(uid, "ru")
			svc.SetStep(uid, StepCity)
		}()
		go func() {
			defer wg.Done()
			_ = svc.IsOnboarding(uid)
			_ = svc.GetState(uid)
		}()
	}
	wg.Wait()
}
