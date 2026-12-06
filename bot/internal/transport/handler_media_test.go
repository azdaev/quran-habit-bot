package transport

import (
	"testing"

	"github.com/azdaev/quran-habit-bot/internal/mushafmedia"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMushafPagePath(t *testing.T) {
	assert.Equal(t, "assets/mushaf_pages/page_12.png", mushafmedia.PagePath(12, false))
	assert.Equal(t, "assets/mushaf_pages_dark/page_12.png", mushafmedia.PagePath(12, true))
}

func TestChunkMediaGroup_AddsCaptionOnlyToLastItemOfLastChunk(t *testing.T) {
	media := make([]any, 0, 12)
	for i := 1; i <= 12; i++ {
		media = append(media, tgbotapi.NewInputMediaPhoto(tgbotapi.FilePath(mushafmedia.PagePath(i, false))))
	}

	chunks := mushafmedia.ChunkMediaGroup(media, "caption")
	require.Len(t, chunks, 2)
	require.Len(t, chunks[0], 10)
	require.Len(t, chunks[1], 2)

	firstChunkLast, ok := chunks[0][9].(tgbotapi.InputMediaPhoto)
	require.True(t, ok)
	assert.Empty(t, firstChunkLast.Caption)

	secondChunkFirst, ok := chunks[1][0].(tgbotapi.InputMediaPhoto)
	require.True(t, ok)
	assert.Empty(t, secondChunkFirst.Caption)

	secondChunkLast, ok := chunks[1][1].(tgbotapi.InputMediaPhoto)
	require.True(t, ok)
	assert.Equal(t, "caption", secondChunkLast.Caption)
}
