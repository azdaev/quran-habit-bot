package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestSettleConfirmation_RemovesButtonsForPhotosAndText(t *testing.T) {
	for _, photo := range []bool{true, false} {
		t.Run(map[bool]string{true: "photo", false: "text"}[photo], func(t *testing.T) {
			var method string
			var params url.Values
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.HasSuffix(r.URL.Path, "/getMe") {
					_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"test"}}`))
					return
				}
				_ = r.ParseForm()
				method = r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
				params = r.PostForm
				_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
			}))
			defer server.Close()
			bot, err := tgbotapi.NewBotAPIWithAPIEndpoint("test", server.URL+"/bot%s/%s")
			require.NoError(t, err)
			h := &Handler{bot: bot, log: logrus.New(), localizationService: localization.NewService(), readingService: reading.NewService(nil)}
			message := &tgbotapi.Message{MessageID: 42, Chat: &tgbotapi.Chat{ID: 1}, Text: "Read?"}
			if photo {
				message.Text = ""
				message.Photo = []tgbotapi.PhotoSize{{FileID: "photo"}}
			}
			h.settleConfirmation(tgbotapi.Update{CallbackQuery: &tgbotapi.CallbackQuery{Message: message}}, &model.User{ID: 1, Language: "en", LastPage: 1, PagesPerPrayer: 1}, 1, false)
			if photo {
				require.Equal(t, "editMessageReplyMarkup", method, "a photo cannot be edited as text")
			} else {
				require.Equal(t, "editMessageText", method)
			}
			var markup tgbotapi.InlineKeyboardMarkup
			require.NotEmpty(t, params.Get("reply_markup"), "confirmed messages must lose their buttons")
			require.NoError(t, json.Unmarshal([]byte(params.Get("reply_markup")), &markup))
			require.Empty(t, markup.InlineKeyboard)
		})
	}
}
