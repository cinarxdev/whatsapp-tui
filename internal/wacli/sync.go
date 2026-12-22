package wacli

import (
	"bufio"
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/proc"
)

func (c *Client) StartSync(ctx context.Context) (<-chan SyncEvent, error) {
	ch := make(chan SyncEvent, 64)
	send := func(ev SyncEvent) {
		select {
		case ch <- ev:
		case <-ctx.Done():
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() { c.watch(ctx, func() { send(SyncEvent{Type: EventChanged}) }) })
	wg.Go(func() {
		wait := 2 * time.Second
		for ctx.Err() == nil {
			began := time.Now()
			reason, loggedOut := c.follow(ctx, send)
			if loggedOut || ctx.Err() != nil {
				return
			}
			if strings.Contains(strings.ToLower(reason), "lock") {
				wait = time.Second
			} else {
				send(SyncEvent{Type: EventOffline, Text: reason})
			}
			if time.Since(began) > time.Minute {
				wait = 2 * time.Second
			}
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
			wait = min(wait*2, 30*time.Second)
		}
	})
	go func() {
		wg.Wait()
		close(ch)
	}()
	return ch, nil
}

func (c *Client) watch(ctx context.Context, changed func()) {
	if s := c.extras(); s != nil {
		s.watch(ctx, changed)
		return
	}
	t := time.NewTicker(4 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			changed()
		}
	}
}

func (c *Client) follow(ctx context.Context, send func(SyncEvent)) (reason string, loggedOut bool) {
	cmd := c.command(ctx, "sync", "--follow", "--events")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err.Error(), false
	}
	if err := proc.Start(cmd); err != nil {
		return err.Error(), false
	}
	sc := bufio.NewScanner(stderr)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if ev, ok := parseEvent(line, c.extras()); ok {
			send(ev)
			loggedOut = loggedOut || ev.Type == EventLoggedOut
		} else if line != "" {
			reason = line
		}
	}
	_ = cmd.Wait()
	return reason, loggedOut
}

func parseEvent(line string, s *store) (SyncEvent, bool) {
	var m map[string]any
	if json.Unmarshal([]byte(line), &m) != nil {
		return SyncEvent{}, false
	}
	if data, ok := m["data"].(map[string]any); ok {
		for k, v := range data {
			if _, taken := m[k]; !taken {
				m[k] = v
			}
		}
	}
	switch strings.ToLower(firstString(m, "event", "type", "name")) {
	case "chat_presence":
		return SyncEvent{
			Type: EventTyping, ChatJID: firstString(m, "chat_jid"), Sender: s.name(firstString(m, "sender_jid")),
			Active: firstString(m, "state") == "composing", Recording: firstString(m, "media") == "audio",
		}, true
	case "presence":
		return SyncEvent{Type: EventPresence, ChatJID: firstString(m, "jid"), Active: boolOf(m, "online"), LastSeen: timeOf(m, "last_seen")}, true
	case "connected":
		return SyncEvent{Type: EventConnected}, true
	case "disconnected", "stale":
		return SyncEvent{Type: EventOffline}, true
	case "logged_out":
		return SyncEvent{Type: EventLoggedOut}, true
	case "offline_sync_preview":
		return SyncEvent{Type: EventBacklog, Active: true, Total: intOf(m, "messages")}, true
	case "offline_sync_completed":
		return SyncEvent{Type: EventBacklog}, true
	case "progress":
		if n := intOf(m, "messages_synced"); n > 0 {
			return SyncEvent{Type: EventBacklog, Active: true, Done: n}, true
		}
	}
	return SyncEvent{}, false
}
