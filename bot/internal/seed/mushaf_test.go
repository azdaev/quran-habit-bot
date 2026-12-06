package seed

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/service/reading"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSender struct {
	calls int
	// throttleFor returns a 429 carrying no retry_after this many times before
	// succeeding — the shape Telegram uses when it declines to name a delay.
	throttleFor int
	// failWith, when set, is returned instead of a successful send.
	failWith error
}

func (f *fakeSender) Send(tgbotapi.Chattable) (tgbotapi.Message, error) {
	if f.throttleFor > 0 {
		f.throttleFor--
		return tgbotapi.Message{}, &tgbotapi.Error{
			Code:               429,
			Message:            "Too Many Requests",
			ResponseParameters: tgbotapi.ResponseParameters{RetryAfter: 0},
		}
	}
	if f.failWith != nil {
		return tgbotapi.Message{}, f.failWith
	}
	f.calls++
	return tgbotapi.Message{
		Photo: []tgbotapi.PhotoSize{{FileID: "thumb"}, {FileID: fmt.Sprintf("file-%d", f.calls)}},
	}, nil
}

type fakeStore struct {
	cached map[int]string
	saved  map[int]string
	dark   bool
	photo  bool
}

func newStore(cachedPages ...int) *fakeStore {
	s := &fakeStore{cached: map[int]string{}, saved: map[int]string{}}
	for _, p := range cachedPages {
		s.cached[p] = fmt.Sprintf("existing-%d", p)
	}
	return s
}

func (s *fakeStore) GetFileIDs(_ context.Context, pages []int, _, _ bool) (map[int]string, error) {
	out := map[int]string{}
	for _, p := range pages {
		if id, ok := s.cached[p]; ok {
			out[p] = id
		}
	}
	return out, nil
}

func (s *fakeStore) SaveFileID(_ context.Context, page int, fileID string, dark, photo bool) error {
	s.saved[page] = fileID
	s.dark = dark
	s.photo = photo
	return nil
}

// pageDir writes an empty page_N.png for every page in the Mushaf, minus any
// listed in `omit`. The seeder only stats these, it never reads them.
func pageDir(t *testing.T, omit ...int) string {
	t.Helper()
	skip := map[int]bool{}
	for _, p := range omit {
		skip[p] = true
	}
	dir := t.TempDir()
	for p := 1; p <= reading.TotalQuranPages; p++ {
		if skip[p] {
			continue
		}
		path := filepath.Join(dir, fmt.Sprintf("page_%d.png", p))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
	}
	return dir
}

func opts(dir string) Options {
	return Options{Dir: dir, ChatID: 42, Delay: time.Nanosecond}
}

func quietLogger() *logrus.Logger {
	l := logrus.New()
	l.SetOutput(os.NewFile(0, os.DevNull))
	l.SetLevel(logrus.PanicLevel)
	return l
}

func TestMushafUploadsOnlyMissingPages(t *testing.T) {
	// Everything cached except three pages: a re-run must cost three uploads,
	// not 604. This is what makes an interrupted seed resumable.
	all := make([]int, 0, reading.TotalQuranPages)
	for p := 1; p <= reading.TotalQuranPages; p++ {
		if p == 7 || p == 300 || p == 604 {
			continue
		}
		all = append(all, p)
	}
	store := newStore(all...)
	sender := &fakeSender{}

	require.NoError(t, Mushaf(context.Background(), sender, store, quietLogger(), opts(pageDir(t))))

	assert.Equal(t, 3, sender.calls)
	assert.Equal(t, map[int]string{7: "file-1", 300: "file-2", 604: "file-3"}, store.saved)
}

func TestMushafSkipsEverythingWhenCacheIsFull(t *testing.T) {
	all := make([]int, 0, reading.TotalQuranPages)
	for p := 1; p <= reading.TotalQuranPages; p++ {
		all = append(all, p)
	}
	store := newStore(all...)
	sender := &fakeSender{}

	require.NoError(t, Mushaf(context.Background(), sender, store, quietLogger(), opts(pageDir(t))))

	assert.Zero(t, sender.calls, "a full cache must not upload anything")
	assert.Empty(t, store.saved)
}

func TestMushafForceReuploadsCachedPages(t *testing.T) {
	// The token-change case: every file_id is invalid even though the rows exist.
	all := make([]int, 0, reading.TotalQuranPages)
	for p := 1; p <= reading.TotalQuranPages; p++ {
		all = append(all, p)
	}
	store := newStore(all...)
	sender := &fakeSender{}

	o := opts(pageDir(t))
	o.Force = true
	require.NoError(t, Mushaf(context.Background(), sender, store, quietLogger(), o))

	assert.Equal(t, reading.TotalQuranPages, sender.calls)
	assert.Len(t, store.saved, reading.TotalQuranPages)
}

func TestMushafFailsBeforeUploadingWhenAPageIsMissing(t *testing.T) {
	// Discovering a missing file on page 300 after 299 uploads would leave the
	// cache half-written, so the directory is verified up front.
	store := newStore()
	sender := &fakeSender{}

	err := Mushaf(context.Background(), sender, store, quietLogger(), opts(pageDir(t, 300)))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "page 300")
	assert.Zero(t, sender.calls, "nothing may be uploaded when the directory is incomplete")
	assert.Empty(t, store.saved)
}

func TestMushafRecordsDarkFlag(t *testing.T) {
	store := newStore()
	sender := &fakeSender{}

	o := opts(pageDir(t))
	o.Dark = true
	require.NoError(t, Mushaf(context.Background(), sender, store, quietLogger(), o))

	assert.True(t, store.dark, "dark pages must land in photo_file_id_dark")
	assert.True(t, store.photo, "the seed uploads photos, so it must write the photo column")
}

// allButPage returns every page except one, for building a store where a single
// page is left to seed.
func allButPage(skip int) []int {
	out := make([]int, 0, reading.TotalQuranPages)
	for p := 1; p <= reading.TotalQuranPages; p++ {
		if p != skip {
			out = append(out, p)
		}
	}
	return out
}

func TestMushafRetriesRateLimitWithoutRetryAfter(t *testing.T) {
	// Telegram answers a burst with 429 and does not always say how long to
	// wait. Treating that as fatal would abandon a run that is minutes long.
	store := newStore(allButPage(1)...)
	sender := &fakeSender{throttleFor: 2}

	require.NoError(t, Mushaf(context.Background(), sender, store, quietLogger(), opts(pageDir(t))))

	assert.Equal(t, 1, sender.calls)
	assert.Equal(t, map[int]string{1: "file-1"}, store.saved)
}

func TestMushafDoesNotRetryOrdinaryErrors(t *testing.T) {
	// Only throttling is worth waiting out. A bad token or an unreachable host
	// must surface immediately instead of sleeping through five attempts.
	store := newStore(allButPage(1)...)
	sender := &fakeSender{failWith: &tgbotapi.Error{Code: 401, Message: "Unauthorized"}}

	err := Mushaf(context.Background(), sender, store, quietLogger(), opts(pageDir(t)))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "Unauthorized")
	assert.Empty(t, store.saved)
}

func TestMushafRequiresDirAndChat(t *testing.T) {
	store := newStore()
	sender := &fakeSender{}

	err := Mushaf(context.Background(), sender, store, quietLogger(), Options{ChatID: 1})
	assert.ErrorContains(t, err, "--dir")

	err = Mushaf(context.Background(), sender, store, quietLogger(), Options{Dir: t.TempDir()})
	assert.ErrorContains(t, err, "--chat")
}
