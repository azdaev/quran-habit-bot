package mushafmedia

import (
	"fmt"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// PagePath returns the on-disk image path for a Mushaf page.
func PagePath(page int, dark bool) string {
	dir := "assets/mushaf_pages"
	if dark {
		dir = "assets/mushaf_pages_dark"
	}
	return fmt.Sprintf("%s/page_%d.png", dir, page)
}

// PageFile returns either a cached Telegram file reference or an on-disk path.
func PageFile(page int, cached map[int]string, dark bool) tgbotapi.RequestFileData {
	if fileID, ok := cached[page]; ok {
		return tgbotapi.FileID(fileID)
	}
	return tgbotapi.FilePath(PagePath(page, dark))
}

// PageMedia returns the album item for a page: a photo when photo is true, a
// document otherwise. Pages go out as photos (they render inline and an album
// is a collage); documents remain only for pages whose photo file_id has not
// been seeded yet. A photo file_id and a document file_id are not
// interchangeable, so the caller must pass the kind the cache was read with.
func PageMedia(page int, cached map[int]string, dark, photo bool) any {
	file := PageFile(page, cached, dark)
	if photo {
		return tgbotapi.NewInputMediaPhoto(file)
	}
	return tgbotapi.NewInputMediaDocument(file)
}

// PageMessage builds the single-page message: the page with its caption and
// buttons in one bubble, via sendPhoto or sendDocument.
func PageMessage(chatID int64, page int, cached map[int]string, dark, photo bool, caption string, markup any) tgbotapi.Chattable {
	file := PageFile(page, cached, dark)
	if photo {
		p := tgbotapi.NewPhoto(chatID, file)
		p.Caption = caption
		p.ReplyMarkup = markup
		return p
	}
	d := tgbotapi.NewDocument(chatID, file)
	d.Caption = caption
	d.ReplyMarkup = markup
	return d
}

// SentFileID returns the file_id Telegram assigned to a sent page: the largest
// photo size, or the document. "" when the message carries neither.
func SentFileID(msg tgbotapi.Message) string {
	if n := len(msg.Photo); n > 0 {
		return msg.Photo[n-1].FileID
	}
	if msg.Document != nil {
		return msg.Document.FileID
	}
	return ""
}

// MaxCaptionLen is Telegram's ceiling for a photo or document caption.
const MaxCaptionLen = 1024

const maxAlbumSize = 10

// ChunkMediaGroup splits media into Telegram album-sized batches and applies
// the caption to the last item of the last chunk.
func ChunkMediaGroup(media []any, caption string) [][]any {
	if len(media) == 0 {
		return nil
	}

	chunks := make([][]any, 0, (len(media)+maxAlbumSize-1)/maxAlbumSize)
	for i := 0; i < len(media); i += maxAlbumSize {
		end := i + maxAlbumSize
		if end > len(media) {
			end = len(media)
		}

		chunk := make([]any, end-i)
		copy(chunk, media[i:end])
		if end == len(media) && caption != "" {
			chunk[len(chunk)-1] = withCaption(chunk[len(chunk)-1], caption)
		}
		chunks = append(chunks, chunk)
	}

	return chunks
}

func withCaption(item any, caption string) any {
	switch m := item.(type) {
	case tgbotapi.InputMediaPhoto:
		m.Caption = caption
		return m
	case tgbotapi.InputMediaDocument:
		m.Caption = caption
		return m
	}
	return item
}

// Telegram file_ids are base64url text; the ones this bot stores run 71-75
// characters. minFileIDLen is deliberately well below that — the point is to
// reject obvious garbage (an empty string, a hand-typed placeholder), not to
// second-guess Telegram's format.
const minFileIDLen = 20

// ValidFileID reports whether s is plausibly a Telegram file_id.
//
// A cached file_id that Telegram rejects is permanently poisonous: the send
// fails with "wrong remote file identifier specified", the prayer task burns
// its three attempts, and the user silently never receives that page again.
// Prod carried `test_dark_id` on page 181 (dark) for exactly that reason.
// Screening both the read and the write turns a permanent hard failure into an
// ordinary cache miss, which callers already log and can re-seed.
func ValidFileID(s string) bool {
	if len(s) < minFileIDLen {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}
