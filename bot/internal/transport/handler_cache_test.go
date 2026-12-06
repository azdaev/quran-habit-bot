package transport

import (
	"context"
	"io"
	"testing"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

// testLogger is a logger that discards output; Handler treats log as a required
// dependency (NewHandler injects it), so tests that build one directly supply it.
func testLogger() *logrus.Logger {
	l := logrus.New()
	l.SetOutput(io.Discard)
	return l
}

type mockFileIDCache struct {
	fileIDs map[int]string
	saved   map[int]string
}

func (m *mockFileIDCache) GetFileIDs(_ context.Context, pageNumbers []int, dark, photo bool) (map[int]string, error) {
	if dark || !photo {
		return make(map[int]string), nil
	}
	result := make(map[int]string)
	for _, p := range pageNumbers {
		if fid, ok := m.fileIDs[p]; ok {
			result[p] = fid
		}
	}
	return result, nil
}

func (m *mockFileIDCache) SaveFileID(_ context.Context, pageNumber int, fileID string, _, _ bool) error {
	if m.saved == nil {
		m.saved = make(map[int]string)
	}
	m.saved[pageNumber] = fileID
	return nil
}

func TestBuildMediaGroup_WithCache(t *testing.T) {
	cache := &mockFileIDCache{
		fileIDs: map[int]string{
			10: "cached_file_id_10",
			11: "cached_file_id_11",
		},
	}

	h := &Handler{
		readingService: reading.NewService(nil),
		fileIDCache:    cache,
		log:            testLogger(),
	}

	user := &model.User{LastPage: 10, PagesPerPrayer: 3, ID: 1}
	mediaGroup, photo := h.buildMediaGroup(context.Background(), user, false)

	assert.True(t, photo, "no complete document set either, so the miss goes to disk as a photo")
	assert.Equal(t, 3, len(mediaGroup))

	// Pages 10, 11 should use cached file_ids
	assert.Equal(t, tgbotapi.FileID("cached_file_id_10"), mediaGroup[0].(tgbotapi.InputMediaPhoto).Media)
	assert.Equal(t, tgbotapi.FileID("cached_file_id_11"), mediaGroup[1].(tgbotapi.InputMediaPhoto).Media)

	// Page 12 not in cache, should fall back to FilePath
	assert.Equal(t, tgbotapi.FilePath("assets/mushaf_pages/page_12.png"), mediaGroup[2].(tgbotapi.InputMediaPhoto).Media)
}

func TestBuildMediaGroup_NilCache(t *testing.T) {
	h := &Handler{
		readingService: reading.NewService(nil),
		fileIDCache:    nil,
		log:            testLogger(),
	}

	user := &model.User{LastPage: 1, PagesPerPrayer: 2, ID: 1}
	mediaGroup, photo := h.buildMediaGroup(context.Background(), user, false)

	assert.True(t, photo)
	assert.Equal(t, 2, len(mediaGroup))
	assert.Equal(t, tgbotapi.FilePath("assets/mushaf_pages/page_1.png"), mediaGroup[0].(tgbotapi.InputMediaPhoto).Media)
	assert.Equal(t, tgbotapi.FilePath("assets/mushaf_pages/page_2.png"), mediaGroup[1].(tgbotapi.InputMediaPhoto).Media)
}
