package transport

import (
	"sync"
	"time"
)

// confirmTTL is how long a confirmed message stays claimed. Long enough to
// cover a burst of taps and a Telegram callback retry, short enough that the
// map cannot grow without bound.
const confirmTTL = 2 * time.Minute

// confirmGuard makes a reading confirmation happen once per message.
//
// The buttons live on a message that stays in the chat until the confirmation
// finishes, so a second tap — impatience, a fat finger, or Telegram redelivering
// the callback — runs the whole flow again: a second row in user_confirmed_read
// and a second advance of the reading position. In production 1039 confirmations
// landed under 500ms after the previous one with identical page counts, across
// 353 users, who were silently skipped past pages they never read.
//
// Deliberately in memory: the claim only has to outlive a burst of taps on one
// message, and losing it on restart costs at most one duplicate.
// confirmKey identifies one message. Telegram numbers messages per chat, so the
// message ID alone collides across users — and a collision here silently drops a
// real confirmation, which is worse than the duplicate this guard exists to stop.
type confirmKey struct {
	chatID    int64
	messageID int64
}

type confirmGuard struct {
	mu   sync.Mutex
	seen map[confirmKey]time.Time // chat+message -> when it was claimed
}

func newConfirmGuard() *confirmGuard {
	return &confirmGuard{seen: make(map[confirmKey]time.Time)}
}

// claim reports whether the caller owns this message's confirmation. The first
// call for a message returns true; every later call returns false until the
// entry expires.
func (g *confirmGuard) claim(chatID, messageID int64) bool {
	now := time.Now()

	g.mu.Lock()
	defer g.mu.Unlock()

	key := confirmKey{chatID: chatID, messageID: messageID}

	if at, ok := g.seen[key]; ok && now.Sub(at) < confirmTTL {
		return false
	}

	// Opportunistic sweep: cheaper than a goroutine, and the map only grows on
	// the same path that cleans it.
	for k, at := range g.seen {
		if now.Sub(at) >= confirmTTL {
			delete(g.seen, k)
		}
	}

	g.seen[key] = now
	return true
}
