package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"strings"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Rich messages (Bot API 10.1, June 2026) are sent as an html string with a
// few structural tags: <h3>, <table compact>, <aside><cite>, <tg-document>.
// telegram-bot-api v5.5.1 predates them, so the request is built by hand and
// goes through MakeRequest. Field names follow
// https://core.telegram.org/bots/api#inputrichmessage.

// richMedia binds a tg://photo?id=<ID> or tg://document?id=<ID> link inside
// the html to a Telegram file.
type richMedia struct {
	ID    string   `json:"id"`
	Media richFile `json:"media"`
}

type richFile struct {
	Type  string `json:"type"`  // "photo" or "document"
	Media string `json:"media"` // Telegram file_id
}

func richPageMedia(id, fileID string, photo bool) richMedia {
	kind := "document"
	if photo {
		kind = "photo"
	}
	return richMedia{ID: id, Media: richFile{Type: kind, Media: fileID}}
}

type richPayload struct {
	HTML  string      `json:"html"`
	Media []richMedia `json:"media,omitempty"`
}

func (h *Handler) richParams(chatID int64, html string, media []richMedia, markup any, silent bool) (tgbotapi.Params, error) {
	p := tgbotapi.Params{}
	p.AddNonZero64("chat_id", chatID)
	p.AddBool("disable_notification", silent)
	if err := p.AddInterface("rich_message", richPayload{HTML: html, Media: media}); err != nil {
		return nil, err
	}
	if markup != nil {
		if err := p.AddInterface("reply_markup", markup); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// sendRich sends one rich message. markup may be an inline or a reply keyboard.
// Blocked users are handled the same way as for ordinary sends.
func (h *Handler) sendRich(ctx context.Context, user *model.User, html string, media []richMedia, markup any, silent bool) (tgbotapi.Message, error) {
	return h.sendRichUpload(ctx, user, html, media, nil, markup, silent)
}

// sendRichUpload is sendRich with freshly generated files: a media entry whose
// Media is "attach://<name>" is uploaded from the matching RequestFile, the way
// sendPhoto takes FileBytes. Used for the /stats heatmap, which has no file_id.
func (h *Handler) sendRichUpload(ctx context.Context, user *model.User, html string, media []richMedia, files []tgbotapi.RequestFile, markup any, silent bool) (tgbotapi.Message, error) {
	params, err := h.richParams(user.ID, html, media, markup, silent)
	if err != nil {
		return tgbotapi.Message{}, err
	}

	return sendWithUser(h, ctx, user, "rich message", func() (tgbotapi.Message, error) {
		var resp *tgbotapi.APIResponse
		var err error
		if len(files) > 0 {
			resp, err = h.bot.UploadFiles("sendRichMessage", params, files)
		} else {
			resp, err = h.bot.MakeRequest("sendRichMessage", params)
		}
		if err != nil {
			return tgbotapi.Message{}, err
		}
		var msg tgbotapi.Message
		if err := json.Unmarshal(resp.Result, &msg); err != nil {
			return tgbotapi.Message{}, fmt.Errorf("sendRichMessage: decode: %w", err)
		}
		return msg, nil
	})
}

// richParagraphs turns plain text into <p> blocks: a blank line starts a new
// paragraph, a single newline becomes <br>.
func richParagraphs(text string) string {
	var b strings.Builder
	for _, para := range strings.Split(text, "\n\n") {
		if para == "" {
			continue
		}
		b.WriteString("<p>" + strings.ReplaceAll(html.EscapeString(para), "\n", "<br>") + "</p>")
	}
	return b.String()
}

// richPagesHTML lays out a multi-page reading as one message: the context
// line, the pages (photos, or documents for a not yet re-seeded page), then
// the question. ok is false when a page has no cached file_id: a rich message
// cannot upload a file from disk, so the caller falls back to an album.
func richPagesHTML(pages []int, cached map[int]string, photo bool, pageCaption, question string) (string, []richMedia, bool) {
	media := make([]richMedia, 0, len(pages))
	var b strings.Builder
	b.WriteString(richParagraphs(pageCaption))
	// More than one page goes into a slideshow: stacked full-width images turn
	// a 10-page prayer into a message the user has to scroll past. A slideshow
	// is one swipeable block whatever the page count.
	slideshow := photo && len(pages) > 1
	if slideshow {
		b.WriteString("<tg-slideshow>")
	}
	for _, page := range pages {
		fileID, ok := cached[page]
		if !ok {
			return "", nil, false
		}
		id := fmt.Sprintf("p%d", page)
		media = append(media, richPageMedia(id, fileID, photo))
		if photo {
			fmt.Fprintf(&b, `<img src="tg://photo?id=%s"/>`, id)
		} else {
			fmt.Fprintf(&b, `<tg-document src="tg://document?id=%s"></tg-document>`, id)
		}
	}
	if slideshow {
		b.WriteString("</tg-slideshow>")
	}
	b.WriteString(richParagraphs(question))
	return b.String(), media, true
}

// handleRichPreview is the admin command /richpreview: it sends the three rich
// variants (multi-page prompt, weekly summary, re-engagement) to the admin
// regardless of RICH_MESSAGES, so they can be checked on a real client before
// the flag is turned on. The buttons are live: «Все 3» records a reading.
func (h *Handler) handleRichPreview(ctx context.Context, update tgbotapi.Update) error {
	userID := update.Message.From.ID
	if !h.isAdmin(userID) {
		return nil
	}

	user, err := h.userService.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}

	preview := *user
	if preview.PagesPerPrayer < 3 {
		preview.PagesPerPrayer = 3
	}
	question, buttons := h.getConfirmationMessageAndButtons(&preview)
	if _, err := h.sendRichPages(ctx, &preview, question, buttons, resolveTheme(user, "")); err != nil {
		h.sendMessage(ctx, userID, "❌ rich pages: "+err.Error())
	}

	if err := h.sendWeeklySummary(ctx, user, &reading.ReadingSummary{WeeklyPagesRead: 9, CurrentStreak: 6}, true); err != nil {
		h.sendMessage(ctx, userID, "❌ weekly summary: "+err.Error())
	}

	if err := h.sendReengagement(ctx, user, true); err != nil {
		h.sendMessage(ctx, userID, "❌ reengagement: "+err.Error())
	}

	return nil
}

// Reply keyboard with a Mini App button. v5.5.1 has no web_app field on
// KeyboardButton, so the markup is a plain JSON struct.
type replyKeyboard struct {
	Keyboard       [][]replyButton `json:"keyboard"`
	ResizeKeyboard bool            `json:"resize_keyboard"`
}

type replyButton struct {
	Text   string      `json:"text"`
	WebApp *webAppInfo `json:"web_app,omitempty"`
}

type webAppInfo struct {
	URL string `json:"url"`
}
