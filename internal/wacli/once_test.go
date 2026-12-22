package wacli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv("WATUI_FAKE_WACLI"); mode != "" {
		fakeWacli(mode)
		return
	}
	os.Exit(m.Run())
}

func fakeWacli(mode string) {
	log := os.Getenv("WATUI_FAKE_LOG")
	f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	fmt.Fprintln(f, strings.Join(os.Args[1:], " "))
	f.Close()
	raw, _ := os.ReadFile(log)
	calls := strings.Count(string(raw), "\n")
	switch {
	case mode == "ok":
		fmt.Fprintln(os.Stderr, `{"event":"offline_sync_preview","data":{"messages":60}}`)
		fmt.Fprintln(os.Stderr, `{"event":"progress","data":{"messages_synced":50}}`)
		fmt.Fprintln(os.Stderr, `{"event":"idle_exit","data":{"messages_synced":61}}`)
	case mode == "loggedout":
		fmt.Fprintln(os.Stderr, `{"event":"logged_out","data":{}}`)
	case mode == "fail":
		fmt.Fprintln(os.Stderr, "not authenticated")
		os.Exit(1)
	case mode == "locked" || mode == "locked-once" && calls == 1:
		fmt.Println(`{"success":false,"data":null,"error":"store is locked (another wacli is running?)"}`)
		fmt.Fprintln(os.Stderr, "store is locked (another wacli is running?)")
		os.Exit(1)
	default:
		fmt.Println(`{"success":true,"data":{},"error":null}`)
	}
}

func fakeClient(t *testing.T, mode string) (*Client, func() []string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "calls")
	t.Setenv("WATUI_FAKE_WACLI", mode)
	t.Setenv("WATUI_FAKE_LOG", log)
	c, err := NewClient(Options{Binary: os.Args[0]})
	if err != nil {
		t.Fatal(err)
	}
	return c, func() []string {
		raw, _ := os.ReadFile(log)
		return strings.Split(strings.TrimSpace(string(raw)), "\n")
	}
}

func TestSyncOnce(t *testing.T) {
	c, calls := fakeClient(t, "ok")
	if n, err := c.SyncOnce(context.Background()); n != 61 || err != nil {
		t.Fatal(n, err)
	}
	if got := calls(); len(got) != 1 || !strings.Contains(got[0], "sync --once") || !strings.Contains(got[0], "--presence-mode quiet") {
		t.Fatal(got)
	}
	c, _ = fakeClient(t, "locked")
	if _, err := c.SyncOnce(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	c, _ = fakeClient(t, "fail")
	if _, err := c.SyncOnce(context.Background()); err == nil || err.Error() != "not authenticated" {
		t.Fatal(err)
	}
	c, _ = fakeClient(t, "loggedout")
	if _, err := c.SyncOnce(context.Background()); err == nil || errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
}

func TestSendWaitsForLock(t *testing.T) {
	c, calls := fakeClient(t, "locked-once")
	if err := c.SendText(context.Background(), "1@s.whatsapp.net", "selam", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if got := calls(); len(got) != 2 || got[0] != got[1] {
		t.Fatal(got)
	}
	c, calls = fakeClient(t, "locked")
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	if err := c.SendText(ctx, "1@s.whatsapp.net", "selam", "", "", nil); err == nil {
		t.Fatal("a locked store must still fail in the end")
	}
	before := len(calls())
	if err := c.MarkRead(context.Background(), "1@s.whatsapp.net", true); err == nil || len(calls()) != before+1 {
		t.Fatal("only sends retry", err, calls())
	}
}

func TestBacklogEvents(t *testing.T) {
	var got []SyncEvent
	for _, line := range []string{
		`{"event":"offline_sync_preview","data":{"total":90,"messages":60}}`,
		`{"event":"progress","data":{"messages_synced":25}}`,
		`{"event":"offline_sync_completed","data":{"count":90}}`,
	} {
		ev, ok := parseEvent(line, nil)
		if !ok {
			t.Fatal(line)
		}
		got = append(got, ev)
	}
	want := []SyncEvent{{Type: EventBacklog, Active: true, Total: 60}, {Type: EventBacklog, Active: true, Done: 25}, {Type: EventBacklog}}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}
