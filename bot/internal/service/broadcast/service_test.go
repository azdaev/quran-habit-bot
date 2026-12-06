package broadcast_test

import (
	"context"
	"testing"

	"github.com/azdaev/quran-habit-bot/internal/service/broadcast"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- mock repository ---

type mockRepo struct {
	activeIDs   []int64
	noCityIDs   []int64
	inactiveIDs []int64
	tasks       []broadcastTask
}

type broadcastTask struct {
	recipientIDs []int64
	text         string
}

func (m *mockRepo) GetActiveNonBlockedUserIDs(_ context.Context) ([]int64, error) {
	return m.activeIDs, nil
}

func (m *mockRepo) GetUserIDsWithoutCity(_ context.Context) ([]int64, error) {
	return m.noCityIDs, nil
}

func (m *mockRepo) GetUserIDsInactive(_ context.Context, _ int) ([]int64, error) {
	return m.inactiveIDs, nil
}

func (m *mockRepo) CreateBroadcastTasks(_ context.Context, recipientIDs []int64, text string) error {
	m.tasks = append(m.tasks, broadcastTask{recipientIDs, text})
	return nil
}

func newSvc(repo broadcast.Repository) *broadcast.Service {
	return broadcast.NewService(repo)
}

// --- SegmentFromCallbackData ---

func TestSegmentFromCallbackData_All(t *testing.T) {
	svc := newSvc(&mockRepo{})
	seg, ok := svc.SegmentFromCallbackData(broadcast.CallbackAll)
	require.True(t, ok)
	assert.Equal(t, broadcast.SegmentAll, seg)
}

func TestSegmentFromCallbackData_NoCity(t *testing.T) {
	svc := newSvc(&mockRepo{})
	seg, ok := svc.SegmentFromCallbackData(broadcast.CallbackNoCity)
	require.True(t, ok)
	assert.Equal(t, broadcast.SegmentNoCity, seg)
}

func TestSegmentFromCallbackData_Inactive30d(t *testing.T) {
	svc := newSvc(&mockRepo{})
	seg, ok := svc.SegmentFromCallbackData(broadcast.CallbackInactive30d)
	require.True(t, ok)
	assert.Equal(t, broadcast.SegmentInactive30d, seg)
}

func TestSegmentFromCallbackData_Unknown(t *testing.T) {
	svc := newSvc(&mockRepo{})
	_, ok := svc.SegmentFromCallbackData("broadcast_seg_unknown")
	assert.False(t, ok)
}

// --- HumanName ---

func TestHumanName_AllSegments(t *testing.T) {
	assert.NotEmpty(t, broadcast.SegmentAll.HumanName())
	assert.NotEmpty(t, broadcast.SegmentNoCity.HumanName())
	assert.NotEmpty(t, broadcast.SegmentInactive30d.HumanName())
	assert.NotEmpty(t, broadcast.Segment(0).HumanName())
}

// --- GetRecipientIDs ---

func TestGetRecipientIDs_All(t *testing.T) {
	repo := &mockRepo{activeIDs: []int64{1, 2, 3}}
	svc := newSvc(repo)

	ids, err := svc.GetRecipientIDs(context.Background(), broadcast.SegmentAll)
	require.NoError(t, err)
	assert.Equal(t, []int64{1, 2, 3}, ids)
}

func TestGetRecipientIDs_NoCity(t *testing.T) {
	repo := &mockRepo{noCityIDs: []int64{10, 20}}
	svc := newSvc(repo)

	ids, err := svc.GetRecipientIDs(context.Background(), broadcast.SegmentNoCity)
	require.NoError(t, err)
	assert.Equal(t, []int64{10, 20}, ids)
}

func TestGetRecipientIDs_Inactive30d(t *testing.T) {
	repo := &mockRepo{inactiveIDs: []int64{100}}
	svc := newSvc(repo)

	ids, err := svc.GetRecipientIDs(context.Background(), broadcast.SegmentInactive30d)
	require.NoError(t, err)
	assert.Equal(t, []int64{100}, ids)
}

func TestGetRecipientIDs_UnknownSegmentReturnsNil(t *testing.T) {
	svc := newSvc(&mockRepo{})
	ids, err := svc.GetRecipientIDs(context.Background(), broadcast.Segment(99))
	require.NoError(t, err)
	assert.Nil(t, ids)
}

// --- EnqueueBroadcast ---

func TestEnqueueBroadcast_CreatesTasks(t *testing.T) {
	repo := &mockRepo{}
	svc := newSvc(repo)

	err := svc.EnqueueBroadcast(context.Background(), []int64{1, 2, 3}, "hello world")
	require.NoError(t, err)

	require.Len(t, repo.tasks, 1)
	assert.Equal(t, []int64{1, 2, 3}, repo.tasks[0].recipientIDs)
	assert.Equal(t, "hello world", repo.tasks[0].text)
}

func TestEnqueueBroadcast_EmptyRecipients(t *testing.T) {
	repo := &mockRepo{}
	svc := newSvc(repo)

	err := svc.EnqueueBroadcast(context.Background(), []int64{}, "message")
	require.NoError(t, err)
	// CreateBroadcastTasks is still called; repo decides what to do with empty list
	require.Len(t, repo.tasks, 1)
	assert.Empty(t, repo.tasks[0].recipientIDs)
}

// --- Full flow: SegmentFromCallbackData → GetRecipientIDs → EnqueueBroadcast ---

func TestBroadcastFlow_AllSegment(t *testing.T) {
	repo := &mockRepo{activeIDs: []int64{5, 6, 7}}
	svc := newSvc(repo)

	seg, ok := svc.SegmentFromCallbackData(broadcast.CallbackAll)
	require.True(t, ok)

	ids, err := svc.GetRecipientIDs(context.Background(), seg)
	require.NoError(t, err)

	err = svc.EnqueueBroadcast(context.Background(), ids, "Ramadan Mubarak!")
	require.NoError(t, err)

	require.Len(t, repo.tasks, 1)
	assert.Equal(t, []int64{5, 6, 7}, repo.tasks[0].recipientIDs)
	assert.Equal(t, "Ramadan Mubarak!", repo.tasks[0].text)
}
