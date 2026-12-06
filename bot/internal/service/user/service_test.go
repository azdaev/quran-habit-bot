package user_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/model"
	usersvc "github.com/azdaev/quran-habit-bot/internal/service/user"
	"github.com/jackc/pgx/v5"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- mock repository ---

type mockRepo struct {
	users      map[int64]*model.User
	createErr  error
	getErr     error
	blockCalls []blockCall
}

type blockCall struct {
	userID    int64
	isBlocked bool
}

func newMockRepo() *mockRepo {
	return &mockRepo{users: make(map[int64]*model.User)}
}

func (m *mockRepo) CreateUser(_ context.Context, user *model.User) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.users[user.ID] = user
	return nil
}

func (m *mockRepo) UpdateUser(_ context.Context, user *model.User) error {
	m.users[user.ID] = user
	return nil
}

func (m *mockRepo) GetUserByID(_ context.Context, id int64) (*model.User, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	u, ok := m.users[id]
	if !ok {
		return nil, pgx.ErrNoRows
	}
	return u, nil
}

func (m *mockRepo) GetAllUsers(_ context.Context) ([]*model.User, error) {
	out := make([]*model.User, 0, len(m.users))
	for _, u := range m.users {
		out = append(out, u)
	}
	return out, nil
}

func (m *mockRepo) UsersByCity(_ context.Context) (map[string][]*model.User, error) {
	result := make(map[string][]*model.User)
	for _, u := range m.users {
		result[u.City] = append(result[u.City], u)
	}
	return result, nil
}

func (m *mockRepo) GetAllCities(_ context.Context) ([]string, error) {
	seen := make(map[string]bool)
	var cities []string
	for _, u := range m.users {
		if u.City != "" && !seen[u.City] {
			seen[u.City] = true
			cities = append(cities, u.City)
		}
	}
	return cities, nil
}

func (m *mockRepo) UpdateUserLastPage(_ context.Context, id int64, p int) error {
	if u, ok := m.users[id]; ok {
		u.LastPage = p
	}
	return nil
}

func (m *mockRepo) UpdateUserPagesPerPrayer(_ context.Context, id int64, p int) error {
	if u, ok := m.users[id]; ok {
		u.PagesPerPrayer = p
	}
	return nil
}

func (m *mockRepo) IncrementLastPage(_ context.Context, _ int64) error { return nil }
func (m *mockRepo) IncrementLastPageBy(_ context.Context, _ int64, _ int) (int, bool, error) {
	return 0, false, nil
}

func (m *mockRepo) UpdateUserLanguage(_ context.Context, id int64, lang string) error {
	if u, ok := m.users[id]; ok {
		u.Language = lang
	}
	return nil
}

func (m *mockRepo) TrackReading(_ context.Context, _ int64, _, _ int) error { return nil }

func (m *mockRepo) SetUserActive(_ context.Context, id int64, active bool) error {
	if u, ok := m.users[id]; ok {
		u.IsActive = active
	}
	return nil
}

func (m *mockRepo) SetUserBlocked(_ context.Context, id int64, blocked bool) error {
	m.blockCalls = append(m.blockCalls, blockCall{id, blocked})
	if u, ok := m.users[id]; ok {
		if blocked {
			now := time.Now()
			u.BlockedAt = &now
		} else {
			u.BlockedAt = nil
		}
	}
	return nil
}

func (m *mockRepo) CompleteOnboarding(_ context.Context, id int64, lang, city string, page int) error {
	if u, ok := m.users[id]; ok {
		u.Language, u.City, u.LastPage = lang, city, page
	}
	return nil
}

func (m *mockRepo) GetInactiveUsers(_ context.Context, _, _ int) ([]*model.User, error) {
	return nil, nil
}

func (m *mockRepo) MarkReengagementSent(_ context.Context, _ int64) error { return nil }

func (m *mockRepo) ResetUserSettings(_ context.Context, id int64, pages, mask int) error {
	if u, ok := m.users[id]; ok {
		u.PagesPerPrayer = pages
		u.EnabledPrayersMask = mask
	}
	return nil
}

func testSvc(repo usersvc.Repository) *usersvc.Service {
	log := logrus.New()
	log.SetLevel(logrus.ErrorLevel)
	return usersvc.NewService(repo, log)
}

// --- tests ---

func TestEnsureUserExists_CreatesNewUser(t *testing.T) {
	repo := newMockRepo()
	svc := testSvc(repo)

	err := svc.EnsureUserExists(context.Background(), &model.User{ID: 1, City: "London"})
	require.NoError(t, err)
	assert.Contains(t, repo.users, int64(1))
}

func TestEnsureUserExists_ExistingUserNoOp(t *testing.T) {
	repo := newMockRepo()
	repo.users[1] = &model.User{ID: 1, City: "London"}
	svc := testSvc(repo)

	err := svc.EnsureUserExists(context.Background(), &model.User{ID: 1})
	require.NoError(t, err)
	assert.Equal(t, "London", repo.users[1].City, "existing user must not be overwritten")
}

func TestEnsureUserExists_GetErrorPropagates(t *testing.T) {
	repo := newMockRepo()
	repo.getErr = errors.New("db offline")
	svc := testSvc(repo)

	err := svc.EnsureUserExists(context.Background(), &model.User{ID: 1})
	assert.Error(t, err)
}

func TestEnsureUserExistsAndUnblock_UnblocksBlockedUser(t *testing.T) {
	repo := newMockRepo()
	blocked := time.Now()
	repo.users[1] = &model.User{ID: 1, BlockedAt: &blocked}
	svc := testSvc(repo)

	err := svc.EnsureUserExistsAndUnblock(context.Background(), 1, "Moscow")
	require.NoError(t, err)

	require.Len(t, repo.blockCalls, 1)
	assert.Equal(t, int64(1), repo.blockCalls[0].userID)
	assert.False(t, repo.blockCalls[0].isBlocked, "blocked user should be unblocked")
}

func TestEnsureUserExistsAndUnblock_ActiveUserDoesNotCallSetBlocked(t *testing.T) {
	repo := newMockRepo()
	repo.users[1] = &model.User{ID: 1}
	svc := testSvc(repo)

	err := svc.EnsureUserExistsAndUnblock(context.Background(), 1, "")
	require.NoError(t, err)
	assert.Empty(t, repo.blockCalls)
}

func TestUnblockUserIfNeeded_BlockedUser_CallsSetBlocked(t *testing.T) {
	repo := newMockRepo()
	blocked := time.Now()
	repo.users[1] = &model.User{ID: 1, BlockedAt: &blocked}
	svc := testSvc(repo)

	err := svc.UnblockUserIfNeeded(context.Background(), 1)
	require.NoError(t, err)
	require.Len(t, repo.blockCalls, 1)
	assert.False(t, repo.blockCalls[0].isBlocked)
}

func TestUnblockUserIfNeeded_NotBlockedNoOp(t *testing.T) {
	repo := newMockRepo()
	repo.users[1] = &model.User{ID: 1}
	svc := testSvc(repo)

	err := svc.UnblockUserIfNeeded(context.Background(), 1)
	require.NoError(t, err)
	assert.Empty(t, repo.blockCalls)
}

func TestUnblockUserIfNeeded_UnknownUserNoOp(t *testing.T) {
	repo := newMockRepo()
	svc := testSvc(repo)

	// ErrNoRows → service treats as no-op
	err := svc.UnblockUserIfNeeded(context.Background(), 999)
	assert.NoError(t, err)
	assert.Empty(t, repo.blockCalls)
}

func TestGetUserByID_Found(t *testing.T) {
	repo := newMockRepo()
	repo.users[5] = &model.User{ID: 5, City: "Dubai"}
	svc := testSvc(repo)

	u, err := svc.GetUserByID(context.Background(), 5)
	require.NoError(t, err)
	assert.Equal(t, "Dubai", u.City)
}

func TestGetUserByID_NotFound(t *testing.T) {
	repo := newMockRepo()
	svc := testSvc(repo)

	_, err := svc.GetUserByID(context.Background(), 99)
	assert.Error(t, err)
}

func TestUpdateUserCity_UpdatesViaRepo(t *testing.T) {
	repo := newMockRepo()
	repo.users[1] = &model.User{ID: 1, City: "old"}
	svc := testSvc(repo)

	err := svc.UpdateUserCity(context.Background(), 1, "new")
	require.NoError(t, err)
	assert.Equal(t, "new", repo.users[1].City)
}

func TestCompleteOnboarding_DelegatesFields(t *testing.T) {
	repo := newMockRepo()
	repo.users[1] = &model.User{ID: 1}
	svc := testSvc(repo)

	err := svc.CompleteOnboarding(context.Background(), 1, "ru", "kazan", 50)
	require.NoError(t, err)
	assert.Equal(t, "ru", repo.users[1].Language)
	assert.Equal(t, "kazan", repo.users[1].City)
	assert.Equal(t, 50, repo.users[1].LastPage)
}
