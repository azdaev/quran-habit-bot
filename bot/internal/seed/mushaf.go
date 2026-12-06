// Package seed fills the mushaf_file_ids cache by uploading page images to
// Telegram once, as photos, and recording the file_id it hands back.
//
// This exists because the page images are seed-time input, not a runtime
// dependency. The bot sends a page by cached file_id and never touches disk, so
// the PNGs are deliberately absent from the deploy image (see .dockerignore).
// Run this from a checkout that has them:
//
//	./main seed-mushaf --dir assets/mushaf_pages
//	./main seed-mushaf --dir assets/mushaf_pages_dark --dark
//
// Idempotent: pages already in the cache are skipped, so a re-run costs nothing
// and an interrupted run resumes where it stopped. Use --force after a bot token
// change, which invalidates every file_id at once.
package seed

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/mushafmedia"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/sirupsen/logrus"
)

// FileIDStore is the slice of the repository this seeder needs.
type FileIDStore interface {
	GetFileIDs(ctx context.Context, pageNumbers []int, dark, photo bool) (map[int]string, error)
	SaveFileID(ctx context.Context, pageNumber int, fileID string, dark, photo bool) error
}

// Sender is the slice of the Telegram client this seeder needs, narrowed so
// tests can substitute it.
type Sender interface {
	Send(c tgbotapi.Chattable) (tgbotapi.Message, error)
}

type Options struct {
	// Dir holds page_N.png files, one per Mushaf page.
	Dir string
	// Dark seeds photo_file_id_dark instead of photo_file_id.
	Dark bool
	// Force re-uploads pages that are already cached.
	Force bool
	// ChatID receives the uploads; any chat the bot can post to works, the
	// messages are only a means of obtaining file_ids.
	ChatID int64
	// Delay between uploads. Telegram throttles bulk sends to one chat well
	// below its global 30/s ceiling, so this defaults high on purpose.
	Delay time.Duration
}

const defaultDelay = time.Second

// Mushaf uploads every page missing from the cache and records its file_id.
func Mushaf(ctx context.Context, bot Sender, store FileIDStore, log *logrus.Logger, opts Options) error {
	if opts.Dir == "" {
		return errors.New("seed: --dir is required")
	}
	if opts.ChatID == 0 {
		return errors.New("seed: --chat is required (defaults to the first admin ID)")
	}
	if opts.Delay <= 0 {
		opts.Delay = defaultDelay
	}

	pages := make([]int, 0, reading.TotalQuranPages)
	for p := 1; p <= reading.TotalQuranPages; p++ {
		pages = append(pages, p)
	}

	todo := pages
	if !opts.Force {
		cached, err := store.GetFileIDs(ctx, pages, opts.Dark, true)
		if err != nil {
			return fmt.Errorf("seed: read existing file_ids: %w", err)
		}
		todo = todo[:0]
		for _, p := range pages {
			if _, ok := cached[p]; !ok {
				todo = append(todo, p)
			}
		}
		log.WithFields(logrus.Fields{
			"cached": len(cached),
			"todo":   len(todo),
			"dark":   opts.Dark,
		}).Info("seed: cache state")
	}

	if len(todo) == 0 {
		log.Info("seed: nothing to do, every page is already cached")
		return nil
	}

	// Fail before the first upload rather than halfway through: a missing
	// directory is the likely mistake, and finding out on page 300 is worse.
	for _, p := range todo {
		path := filepath.Join(opts.Dir, fmt.Sprintf("page_%d.png", p))
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("seed: page %d: %w", p, err)
		}
	}

	var done int
	for _, p := range todo {
		if err := ctx.Err(); err != nil {
			return err
		}

		path := filepath.Join(opts.Dir, fmt.Sprintf("page_%d.png", p))
		fileID, err := upload(bot, opts.ChatID, path, opts.Delay*5, log)
		if err != nil {
			return fmt.Errorf("seed: page %d: %w", p, err)
		}

		if err := store.SaveFileID(ctx, p, fileID, opts.Dark, true); err != nil {
			return fmt.Errorf("seed: save page %d: %w", p, err)
		}

		done++
		if done%50 == 0 || done == len(todo) {
			log.WithFields(logrus.Fields{"done": done, "total": len(todo)}).Info("seed: progress")
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(opts.Delay):
		}
	}

	log.WithFields(logrus.Fields{"seeded": done, "dark": opts.Dark}).Info("seed: finished")
	return nil
}

const maxRetries = 5

// upload sends one page as a photo and returns the file_id of its largest
// size. Telegram keeps our 878x1641 pages at full resolution (the cap is
// 2560 px), so nothing is lost against the old document upload, and the bot
// delivers photos: a photo file_id and a document file_id are not
// interchangeable, so the kind here must match mushafmedia.PageMedia.
//
// fallbackWait is used when Telegram reports a rate limit without saying how
// long to wait. Treating that as fatal would abandon a run that is minutes long
// over a throttle that clears on its own.
func upload(bot Sender, chatID int64, path string, fallbackWait time.Duration, log *logrus.Logger) (string, error) {
	for attempt := 0; ; attempt++ {
		msg, err := bot.Send(tgbotapi.NewPhoto(chatID, tgbotapi.FilePath(path)))
		if err == nil {
			fileID := mushafmedia.SentFileID(msg)
			if fileID == "" {
				return "", errors.New("telegram returned no photo file_id")
			}
			return fileID, nil
		}

		var tgErr *tgbotapi.Error
		if !errors.As(err, &tgErr) || attempt >= maxRetries {
			return "", err
		}

		// Honour the wait Telegram asks for; fall back when it names none.
		wait := time.Duration(tgErr.RetryAfter) * time.Second
		if tgErr.RetryAfter <= 0 {
			if tgErr.Code != 429 {
				return "", err
			}
			wait = fallbackWait
		}

		log.WithFields(logrus.Fields{
			"wait":    wait,
			"path":    path,
			"attempt": attempt + 1,
		}).Warn("seed: rate limited, backing off")
		time.Sleep(wait)
	}
}
