package transport

import (
	"context"
	"testing"

	"github.com/azdaev/quran-habit-bot/internal/model"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/stretchr/testify/assert"
)

func TestBuildMediaGroup(t *testing.T) {
	handler := Handler{log: testLogger()}

	testCases := []struct {
		name          string
		user          *model.User
		expectedCount int
		expectedPaths []tgbotapi.FilePath
		description   string
	}{
		{
			name:          "Обычный случай - одна страница",
			user:          &model.User{LastPage: 1, PagesPerPrayer: 1, ID: 1},
			expectedCount: 1,
			expectedPaths: []tgbotapi.FilePath{"assets/mushaf_pages/page_1.png"},
			description:   "Пользователь читает 1 страницу с первой страницы",
		},
		{
			name:          "Несколько страниц",
			user:          &model.User{LastPage: 10, PagesPerPrayer: 3, ID: 1},
			expectedCount: 3,
			expectedPaths: []tgbotapi.FilePath{
				tgbotapi.FilePath("assets/mushaf_pages/page_10.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_11.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_12.png"),
			},
			description: "Пользователь читает 3 страницы начиная с 10-й",
		},
		{
			name:          "Максимальное количество страниц",
			user:          &model.User{LastPage: 5, PagesPerPrayer: 10, ID: 1},
			expectedCount: 10,
			expectedPaths: []tgbotapi.FilePath{
				tgbotapi.FilePath("assets/mushaf_pages/page_5.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_6.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_7.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_8.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_9.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_10.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_11.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_12.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_13.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_14.png"),
			},
			description: "Пользователь читает максимальное количество страниц (10)",
		},
		{
			name:          "Страницы близко к концу Корана",
			user:          &model.User{LastPage: 603, PagesPerPrayer: 5, ID: 1},
			expectedCount: 2,
			expectedPaths: []tgbotapi.FilePath{
				tgbotapi.FilePath("assets/mushaf_pages/page_603.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_604.png"),
			},
			description: "Количество страниц ограничивается концом Корана (604 страницы)",
		},
		{
			name:          "Последняя страница Корана",
			user:          &model.User{LastPage: 604, PagesPerPrayer: 1, ID: 1},
			expectedCount: 1,
			expectedPaths: []tgbotapi.FilePath{"assets/mushaf_pages/page_604.png"},
			description:   "Пользователь на последней странице Корана",
		},
		{
			name:          "Граничный случай - PagesPerPrayer = 0",
			user:          &model.User{LastPage: 1, PagesPerPrayer: 0, ID: 1},
			expectedCount: 0,
			expectedPaths: []tgbotapi.FilePath{},
			description:   "Пользователь не настроил количество страниц для чтения",
		},
		{
			name:          "Граничный случай - LastPage больше общего количества страниц",
			user:          &model.User{LastPage: 605, PagesPerPrayer: 1, ID: 1},
			expectedCount: 0,
			expectedPaths: []tgbotapi.FilePath{},
			description:   "Пользователь уже прочитал весь Коран",
		},
		{
			name:          "Граничный случай - LastPage равна общему количеству страниц",
			user:          &model.User{LastPage: 604, PagesPerPrayer: 3, ID: 1},
			expectedCount: 1,
			expectedPaths: []tgbotapi.FilePath{"assets/mushaf_pages/page_604.png"},
			description:   "Пользователь на последней странице, но просит больше страниц",
		},
		{
			name:          "Граничный случай - много страниц близко к концу",
			user:          &model.User{LastPage: 600, PagesPerPrayer: 10, ID: 1},
			expectedCount: 5,
			expectedPaths: []tgbotapi.FilePath{
				tgbotapi.FilePath("assets/mushaf_pages/page_600.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_601.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_602.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_603.png"),
				tgbotapi.FilePath("assets/mushaf_pages/page_604.png"),
			},
			description: "Много страниц запрошено, но ограничено концом Корана",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mediaGroup, photo := handler.buildMediaGroup(context.Background(), tc.user, false)

			assert.True(t, photo, "pages go out as photos")
			assert.Equal(t, tc.expectedCount, len(mediaGroup),
				"Неправильное количество страниц. %s", tc.description)

			for i, expectedPath := range tc.expectedPaths {
				if i < len(mediaGroup) {
					item, ok := mediaGroup[i].(tgbotapi.InputMediaPhoto)
					assert.True(t, ok, "Элемент %d должен быть InputMediaPhoto", i)
					assert.Equal(t, "photo", item.Type,
						"Неправильный тип медиа для страницы %d", i+1)
					assert.Equal(t, expectedPath, item.Media,
						"Неправильный путь к файлу для страницы %d. %s", i+1, tc.description)
				}
			}
		})
	}
}
