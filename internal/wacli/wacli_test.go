package wacli

import (
	"encoding/json"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"testing"
)

func TestApplyReactionKeepsOnePerPerson(t *testing.T) {
	var l []Reaction
	l = applyReaction(l, Reaction{Emoji: "👍", SenderJID: "1:4@s.whatsapp.net"})
	l = applyReaction(l, Reaction{Emoji: "❤️", SenderJID: "1@s.whatsapp.net"})
	l = applyReaction(l, Reaction{Emoji: "😂", SenderJID: "2@s.whatsapp.net"})
	if len(l) != 2 || l[0].Emoji != "❤️" {
		t.Fatalf("got %+v", l)
	}
	if l = applyReaction(l, Reaction{SenderJID: "1@s.whatsapp.net"}); len(l) != 1 || l[0].Emoji != "😂" {
		t.Fatalf("empty emoji must remove the reaction, got %+v", l)
	}
}

func TestTick(t *testing.T) {
	for _, c := range []struct {
		fromMe                   bool
		delivered, read, members int
		group                    bool
		want                     Tick
	}{
		{false, 1, 1, 0, false, TickNone},
		{true, 0, 0, 0, false, TickSent},
		{true, 1, 0, 0, false, TickDelivered},
		{true, 1, 1, 0, false, TickRead},
		{true, 4, 2, 5, true, TickDelivered},
		{true, 4, 4, 5, true, TickRead},
		{true, 0, 1, 0, true, TickDelivered},
	} {
		if got := tick(c.fromMe, c.delivered, c.read, c.members, c.group); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestParseWithoutStore(t *testing.T) {
	raw := json.RawMessage(`{"messages":[
		{"MsgID":"R","ChatJID":"1@s.whatsapp.net","SenderJID":"1@s.whatsapp.net","ReactionToID":"A","ReactionEmoji":"👍","Timestamp":"2026-12-17T01:00:00Z"},
		{"MsgID":"B","ChatJID":"1@s.whatsapp.net","FromMe":true,"Text":"[Audio]","MediaType":"audio","DeliveredTo":1,"ReadBy":1,"Timestamp":"2026-12-17T00:59:00Z"},
		{"MsgID":"A","ChatJID":"1@s.whatsapp.net","SenderJID":"1@s.whatsapp.net","SenderName":"Deniz","Text":"selam","quoted_msg_id":"Q","quoted_text":"Sent image","Timestamp":"2026-12-17T00:58:00Z"}]}`)
	msgs, reactions := (&Client{}).parse(raw)
	if len(msgs) != 2 || len(reactions["A"]) != 1 {
		t.Fatalf("msgs %d reactions %v", len(msgs), reactions)
	}
	if b := msgs[0]; b.Text != "" || b.Tick != TickRead {
		t.Errorf("audio: %+v", b)
	}
	if a := msgs[1]; a.Quote == nil || a.Quote.Text != i18n.T("core.photo") || a.SenderName != "Deniz" {
		t.Errorf("reply: %+v", a)
	}
}

func TestParseEvent(t *testing.T) {
	for line, want := range map[string]SyncEvent{
		`{"event":"chat_presence","data":{"chat_jid":"g","sender_jid":"1@lid","state":"composing","media":"audio"}}`: {Type: EventTyping, ChatJID: "g", Active: true, Recording: true},
		`{"type":"presence","jid":"1@s.whatsapp.net","online":true}`:                                                 {Type: EventPresence, ChatJID: "1@s.whatsapp.net", Active: true},
		`{"event":"logged_out"}`: {Type: EventLoggedOut},
	} {
		if got, ok := parseEvent(line, nil); !ok || got != want {
			t.Errorf("%s: got %+v %v", line, got, ok)
		}
	}
	if _, ok := parseEvent(`{"event":"progress"}`, nil); ok {
		t.Error("unknown events must be ignored")
	}
}

func TestFormatPhone(t *testing.T) {
	for in, want := range map[string]string{
		"905550000001@s.whatsapp.net":     "+90 555 000 00 01",
		"4915550000001:12@s.whatsapp.net": "+4915550000001",
		"destek":                          "destek",
	} {
		if got := FormatPhone(in); got != want {
			t.Errorf("%s: got %s", in, got)
		}
	}
}

func TestMentionsWithoutStore(t *testing.T) {
	var s *store
	if got, names := s.mentions("selam @905550000001"); got != "selam @905550000001" || names != nil {
		t.Fatal(got, names)
	}
}
