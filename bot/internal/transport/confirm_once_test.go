package transport

import (
	"sync"
	"testing"
	"time"
)

func TestConfirmGuard_SecondTapOnSameMessageIsRejected(t *testing.T) {
	g := newConfirmGuard()

	if !g.claim(1, 100) {
		t.Fatal("first tap should be accepted")
	}
	if g.claim(1, 100) {
		t.Fatal("second tap on the same message must be rejected")
	}
}

func TestConfirmGuard_DifferentMessagesAreIndependent(t *testing.T) {
	// Confirming several pending prayer reminders in a row is normal use and
	// must not be mistaken for a double tap.
	g := newConfirmGuard()

	for _, id := range []int64{1, 2, 3} {
		if !g.claim(1, id) {
			t.Fatalf("message %d should be accepted", id)
		}
	}
}

func TestConfirmGuard_SameMessageIDInDifferentChatsIsNotADuplicate(t *testing.T) {
	// Telegram numbers messages per chat, so two users routinely hold the same
	// message ID at the same time. Keying on the ID alone made one user's tap
	// silently swallow another user's reading confirmation for two minutes —
	// the exact loss this guard exists to prevent, only harder to notice.
	g := newConfirmGuard()

	if !g.claim(1001, 42) {
		t.Fatal("first user's tap should be accepted")
	}
	if !g.claim(2002, 42) {
		t.Fatal("a different chat with the same message ID is a different confirmation")
	}
	if g.claim(1001, 42) {
		t.Fatal("the first chat's message is still claimed")
	}
}

func TestConfirmGuard_ClaimExpires(t *testing.T) {
	g := newConfirmGuard()

	if !g.claim(1, 7) {
		t.Fatal("first tap should be accepted")
	}
	// Backdate the claim past its TTL rather than sleeping.
	g.mu.Lock()
	g.seen[confirmKey{chatID: 1, messageID: 7}] = time.Now().Add(-confirmTTL - time.Second)
	g.mu.Unlock()

	if !g.claim(1, 7) {
		t.Fatal("an expired claim should not block a later confirmation")
	}
}

func TestConfirmGuard_SweepsExpiredEntries(t *testing.T) {
	g := newConfirmGuard()

	g.mu.Lock()
	for id := int64(1); id <= 50; id++ {
		g.seen[confirmKey{chatID: id, messageID: id}] = time.Now().Add(-confirmTTL - time.Second)
	}
	g.mu.Unlock()

	g.claim(999, 999)

	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.seen) != 1 {
		t.Fatalf("expired entries should be swept, %d left", len(g.seen))
	}
}

func TestConfirmGuard_ConcurrentTapsYieldOneWinner(t *testing.T) {
	// The real shape of the bug: two callbacks for one message in flight at once.
	g := newConfirmGuard()

	const taps = 8
	var wg sync.WaitGroup
	results := make([]bool, taps)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = g.claim(5, 42)
		}(i)
	}
	wg.Wait()

	won := 0
	for _, ok := range results {
		if ok {
			won++
		}
	}
	if won != 1 {
		t.Fatalf("exactly one tap should win, got %d", won)
	}
}
