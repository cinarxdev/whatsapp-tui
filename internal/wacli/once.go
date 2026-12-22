package wacli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/proc"
)

var ErrBusy = errors.New("store is locked")

func locked(message string) bool {
	message = strings.ToLower(message)
	return strings.Contains(message, "store is locked") || strings.Contains(message, "store locked")
}

func (c *Client) SyncOnce(ctx context.Context) (int, error) {
	cmd := c.command(ctx, "sync", "--once", "--idle-exit", "20s", "--presence-mode", "quiet", "--events")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return 0, err
	}
	if err := proc.Start(cmd); err != nil {
		return 0, err
	}
	stored, reason, loggedOut := 0, "", false
	sc := bufio.NewScanner(stderr)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		var ev struct {
			Event string `json:"event"`
			Data  struct {
				Stored int `json:"messages_synced"`
			} `json:"data"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil || ev.Event == "" {
			if line != "" {
				reason = line
			}
			continue
		}
		stored = max(stored, ev.Data.Stored)
		loggedOut = loggedOut || ev.Event == "logged_out"
	}
	err = cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return stored, ctx.Err()
	case loggedOut:
		return stored, errors.New(i18n.T("background.loggedOut"))
	case err == nil:
		return stored, nil
	case locked(reason):
		return stored, ErrBusy
	case reason != "":
		return stored, errors.New(reason)
	}
	return stored, err
}
