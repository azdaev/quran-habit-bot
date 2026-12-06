package transport

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/mushafmedia"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/sirupsen/logrus"
)

func (h *Handler) cachedFileIDs(ctx context.Context, pages []int, dark, photo bool) map[int]string {
	if h.fileIDCache == nil {
		return nil
	}
	cached, err := h.fileIDCache.GetFileIDs(ctx, pages, dark, photo)
	if err != nil {
		h.log.Errorf("pageFiles: failed to get cached file IDs (photo=%v): %v", photo, err)
		return nil
	}
	return cached
}

// pageFiles resolves the Telegram files for a reading and reports their kind.
//
// Photos come first: a photo renders inline and a photo album is a collage,
// where a document album is a list of «page_98.png, 210 KB». Documents remain
// as the fallback for pages the photo seed has not reached yet, so switching
// kinds cannot silently drop a page. A page cached under neither kind falls
// through to disk as a photo; in production that is a failed send, and
// logCacheMisses names the page.
func (h *Handler) pageFiles(ctx context.Context, pages []int, dark bool) (map[int]string, bool) {
	photos := h.cachedFileIDs(ctx, pages, dark, true)
	if len(photos) == len(pages) {
		return photos, true
	}

	docs := h.cachedFileIDs(ctx, pages, dark, false)
	if len(docs) == len(pages) {
		return docs, false
	}

	h.logCacheMisses(pages, photos, dark)
	return photos, true
}

// logCacheMisses names the pages that fell through to disk. A miss falls back to
// reading the PNG off disk, and the deploy image does not carry those (see
// .dockerignore) — so in production this is a failed send, not a slow one.
// Without this the only symptom is a user who silently never receives their
// reading.
func (h *Handler) logCacheMisses(pages []int, cached map[int]string, dark bool) {
	var missed []int
	for _, page := range pages {
		if _, ok := cached[page]; !ok {
			missed = append(missed, page)
		}
	}
	if len(missed) == 0 {
		return
	}

	h.log.WithFields(logrus.Fields{
		"pages": missed,
		"dark":  dark,
		"path":  mushafmedia.PagePath(missed[0], dark),
	}).Error("mushaf file_id cache miss — falling back to disk; run `main seed-mushaf` to refill")
}

// buildMediaGroup returns the album items for the user's reading and whether
// they are photos.
func (h *Handler) buildMediaGroup(ctx context.Context, user *model.User, dark bool) ([]any, bool) {
	pages := h.readingService.GetPagesToRead(user)
	cached, photo := h.pageFiles(ctx, pages, dark)

	mediaGroup := make([]any, 0, len(pages))
	for _, page := range pages {
		mediaGroup = append(mediaGroup, mushafmedia.PageMedia(page, cached, dark, photo))
	}

	return mediaGroup, photo
}

func (h *Handler) cacheSentFileIDs(ctx context.Context, pages []int, messages []tgbotapi.Message, dark, photo bool) {
	if h.fileIDCache == nil {
		return
	}

	for i, msg := range messages {
		if i >= len(pages) {
			break
		}
		fileID := mushafmedia.SentFileID(msg)
		if fileID == "" {
			continue
		}
		if err := h.fileIDCache.SaveFileID(ctx, pages[i], fileID, dark, photo); err != nil {
			h.log.Errorf("sendPagesToUser: failed to cache file_id for page %d: %v", pages[i], err)
		}
	}
}

func toMessageIDs(messages []tgbotapi.Message) []int64 {
	messageIDs := make([]int64, len(messages))
	for i, message := range messages {
		messageIDs[i] = int64(message.MessageID)
	}
	return messageIDs
}

func (h *Handler) sendPagesToUser(ctx context.Context, user *model.User, caption string, dark bool) ([]int64, error) {
	pages := h.readingService.GetPagesToRead(user)
	mediaGroupRaw, photo := h.buildMediaGroup(ctx, user, dark)
	var allMessages []tgbotapi.Message

	for _, mediaGroup := range mushafmedia.ChunkMediaGroup(mediaGroupRaw, caption) {
		mediaGroupConfig := tgbotapi.NewMediaGroup(user.ID, mediaGroup)
		messages, err := h.sendMediaGroupSafe(ctx, user, mediaGroupConfig)
		if err != nil {
			return nil, fmt.Errorf("sendPagesToUser: SendMediaGroup: %w", err)
		}

		if messages != nil {
			allMessages = append(allMessages, messages...)
		}
	}

	if len(allMessages) == 0 {
		return []int64{}, nil
	}

	h.cacheSentFileIDs(ctx, pages, allMessages, dark, photo)
	return toMessageIDs(allMessages), nil
}

// mergedCaption joins the page context line and the confirmation question into
// one caption, and reports whether the single-message path applies.
//
// It declines on two counts. More than one page needs an album, and Telegram
// refuses reply_markup there. A caption past Telegram's ceiling would be
// rejected outright, and the streak warning plus a repair offer plus the
// question can reach it — so the two-message path takes over rather than
// anything getting cut.
func mergedCaption(pages []int, pageCaption, question string) (string, bool) {
	if len(pages) != 1 {
		return "", false
	}

	merged := pageCaption + "\n\n" + question
	if utf8.RuneCountInString(merged) > mushafmedia.MaxCaptionLen {
		return "", false
	}

	return merged, true
}

// sendOnePageWithButtons delivers a single page and its question as one message.
//
// Telegram refuses reply_markup on sendMediaGroup, so a multi-page reading has
// no choice but to follow its album with a second message carrying the buttons.
// One page is not an album: sendPhoto takes a caption and a keyboard together,
// so the page, its context line and the question arrive as a single bubble.
// That is the common case — 56% of active users read one page a day.
func (h *Handler) sendOnePageWithButtons(ctx context.Context, user *model.User, page int, caption string, buttons [][]tgbotapi.InlineKeyboardButton, dark bool) ([]int64, error) {
	pages := []int{page}
	cached, photo := h.pageFiles(ctx, pages, dark)

	msg := mushafmedia.PageMessage(user.ID, page, cached, dark, photo, caption, tgbotapi.NewInlineKeyboardMarkup(buttons...))

	message, err := sendWithUser(h, ctx, user, "page with buttons", func() (tgbotapi.Message, error) {
		return h.bot.Send(msg)
	})
	if err != nil {
		return nil, fmt.Errorf("sendOnePageWithButtons: %w", err)
	}

	// A blocked user yields the zero Message and no error.
	if message.MessageID == 0 {
		return []int64{}, nil
	}

	h.cacheSentFileIDs(ctx, pages, []tgbotapi.Message{message}, dark, photo)
	return []int64{int64(message.MessageID)}, nil
}

// pageContext is the «12-14 · Сура Аль-Бакара · Джуз 1» line for a reading.
func (h *Handler) pageContext(user *model.User, pages []int) string {
	juz := h.readingService.GetJuzForPage(pages[0])
	juzLabel := h.localizationService.GetMessage(user.Language, localization.KeyJuzLabel, juz)
	return h.readingService.FormatPageContext(pages, user.Language, juzLabel)
}

var errRichPagesUncached = errors.New("rich pages: a page has no cached file_id")

// sendRichPages delivers a multi-page reading as one rich message: context
// line, the pages, the question, and the buttons under it. The buttons carry
// the rich_ prefix so the confirmation knows how to clear them.
func (h *Handler) sendRichPages(ctx context.Context, user *model.User, question string, buttons [][]tgbotapi.InlineKeyboardButton, dark bool) ([]int64, error) {
	pages := h.readingService.GetPagesToRead(user)
	cached, photo := h.pageFiles(ctx, pages, dark)
	body, media, ok := richPagesHTML(pages, cached, photo, h.pageContext(user, pages), question)
	if !ok {
		return nil, errRichPagesUncached
	}

	markup := tgbotapi.NewInlineKeyboardMarkup(prefixCallbacks(buttons, richCallbackPrefix)...)
	message, err := h.sendRich(ctx, user, body, media, markup, false)
	if err != nil {
		return nil, err
	}
	if message.MessageID == 0 {
		return []int64{}, nil
	}
	return []int64{int64(message.MessageID)}, nil
}

// sendPagesToUserWithButtons sends the pages to read and the confirmation
// buttons: as one message when there is a single page or when rich messages
// are on, otherwise as an album followed by a silent button message that
// carries the context line and the question.
func (h *Handler) sendPagesToUserWithButtons(ctx context.Context, user *model.User, caption string, buttons [][]tgbotapi.InlineKeyboardButton, dark bool) ([]int64, error) {
	pages := h.readingService.GetPagesToRead(user)
	pageCaption := h.pageContext(user, pages)

	// A missed yesterday is how this habit usually dies, and the only moment the
	// user is reachable is when they open the bot to read. So the make-up offer
	// rides along with the reading prompt rather than arriving as its own push.
	// RepairPagesRemaining only reads, so asking before the send costs nothing.
	if offer := h.repairOffer(ctx, user); offer != "" {
		caption = offer + "\n\n" + caption
	}

	if merged, ok := mergedCaption(pages, pageCaption, caption); ok {
		return h.sendOnePageWithButtons(ctx, user, pages[0], merged, buttons, dark)
	}

	if h.richEnabled {
		ids, err := h.sendRichPages(ctx, user, caption, buttons, dark)
		if err == nil {
			return ids, nil
		}
		h.log.Warnf("sendPagesToUserWithButtons: rich send failed for user %d, falling back to album: %v", user.ID, err)
	}

	messageIDs, err := h.sendPagesToUser(ctx, user, "", dark)
	if err != nil {
		return nil, fmt.Errorf("sendPagesToUserWithButtons: sendPagesToUser: %w", err)
	}

	if len(messageIDs) == 0 {
		return []int64{}, nil
	}

	buttonMessageID, err := h.sendMessageWithInlineKeyboardRowsSafeSilent(ctx, user, pageCaption+"\n\n"+caption, buttons)
	if err != nil {
		h.log.Errorf("sendPagesToUserWithButtons: failed to send button message: %v", err)
		return messageIDs, nil
	}

	if buttonMessageID > 0 {
		messageIDs = append(messageIDs, buttonMessageID)
	}

	return messageIDs, nil
}
