package handlers

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// connectorSettingContinuityHours is the connector setting that turns on continuity: the number of hours a conversation
// stays open after its last message. Absent, empty, zero, negative or not a number: off, every message gets a fresh
// conversation (the default, see webhookSessionKey for why).
const connectorSettingContinuityHours = "continuity_hours"

// maxContinuityWindow caps the setting so a typo cannot keep one conversation open for years.
const maxContinuityWindow = 72 * time.Hour

// continuityWindow reads the setting; 0 means off.
func continuityWindow(settings map[string]string) time.Duration {
	hours, err := strconv.Atoi(strings.TrimSpace(settings[connectorSettingContinuityHours]))
	if err != nil || hours <= 0 {
		return 0
	}
	return min(time.Duration(hours)*time.Hour, maxContinuityWindow)
}

// isNewConversationCommand reports whether a message is `/new` (Telegram may add `@botname` in a group): the owner asking
// for a fresh conversation. It has no arguments.
func isNewConversationCommand(message string) bool {
	word, rest, _ := strings.Cut(strings.TrimSpace(message), " ")
	if strings.TrimSpace(rest) != "" {
		return false
	}
	name, _, _ := strings.Cut(word, "@")
	return strings.EqualFold(name, "/new")
}

// webhookThreads remembers, per chat, the conversation a message continues and when it was last used. It is in memory: a
// restart ends every open conversation, which only costs the owner a fresh start. The sender check admits one chat per
// connector, so the number of entries is bounded by the connectors.
type webhookThreads struct {
	mu      sync.Mutex
	open    map[string]openThread
	now     func() time.Time // the clock; nil is time.Now (tests set it)
	lastKey string           // the key last issued, so two conversations started in the same second stay apart
	repeats int
}

type openThread struct {
	key  string
	last time.Time
}

func (t *webhookThreads) clock() time.Time {
	if t.now != nil {
		return t.now().UTC()
	}
	return time.Now().UTC()
}

// threadSlot identifies who a conversation belongs to: a chat of one platform in one workspace. A Telegram private chat's ID
// is the person's own ID, the same through every bot, so the same person stays in one thread across the workspace's bots,
// while a different chat never shares it. Nothing here knows that two different chats are the same person: that needs the
// linked channels of cross-channel Phase 1, which are not built.
func threadSlot(workspaceID, connectorType, chatID string) string {
	return workspaceID + "\x00" + connectorType + "\x00" + chatID
}

// keyFor is the conversation ID for a message from a chat. With a window it is the chat's open conversation when the last
// message was within the window, and a new one otherwise; either way the window restarts from this message. Without a
// window every message gets its own.
func (t *webhookThreads) keyFor(workspaceID, connectorType, chatID string, window time.Duration) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.clock()
	slot := threadSlot(workspaceID, connectorType, chatID)
	if window > 0 {
		if cur, ok := t.open[slot]; ok && now.Sub(cur.last) <= window {
			t.open[slot] = openThread{key: cur.key, last: now}
			return cur.key
		}
	}
	key := t.newKey(connectorType, chatID, now)
	if window > 0 {
		if t.open == nil {
			t.open = make(map[string]openThread)
		}
		t.open[slot] = openThread{key: key, last: now}
	}
	return key
}

// reset closes the chat's open conversation, so its next message starts a new one.
func (t *webhookThreads) reset(workspaceID, connectorType, chatID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.open, threadSlot(workspaceID, connectorType, chatID))
}

// newKey is webhookSessionKey's shape, "wb_<type>_<chat>_<time>" (the UI groups sessions by that prefix). A number follows
// when it would equal the key issued just before, which the one-second timestamp alone would merge.
func (t *webhookThreads) newKey(connectorType, chatID string, now time.Time) string {
	key := webhookSessionKeyAt(connectorType, chatID, now)
	if key == t.lastKey {
		t.repeats++
		key += "_" + strconv.Itoa(t.repeats+1)
	} else {
		t.lastKey, t.repeats = key, 0
	}
	return key
}

// webhookSessionKeyAt is webhookSessionKey at a given time.
func webhookSessionKeyAt(platformType, chatID string, at time.Time) string {
	return fmt.Sprintf("wb_%s_%s_%s", platformType, chatID, at.UTC().Format("20060102T150405Z"))
}
