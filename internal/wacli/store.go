package wacli

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

type store struct {
	db      *sql.DB
	session *sql.DB
	self    string

	mu       sync.Mutex
	names    map[string]string
	lids     map[string]string
	loadedAt time.Time
}

func openReadOnly(path string) *sql.DB {
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(1)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil
	}
	if db.Ping() != nil {
		_ = db.Close()
		return nil
	}
	return db
}

func openStore(dir, linkedJID string) *store {
	db := openReadOnly(filepath.Join(dir, "wacli.db"))
	if db == nil {
		return nil
	}
	return &store{db: db, session: openReadOnly(filepath.Join(dir, "session.db")), self: userPart(linkedJID)}
}

func (s *store) close() {
	_ = s.db.Close()
	if s.session != nil {
		_ = s.session.Close()
	}
}

func userPart(jid string) string {
	user, _, _ := strings.Cut(jid, "@")
	user, _, _ = strings.Cut(user, ":")
	return user
}

func (s *store) loadNames() {
	if time.Since(s.loadedAt) < 2*time.Minute {
		return
	}
	s.loadedAt = time.Now()
	names, lids := map[string]string{}, map[string]string{}
	collect := func(db *sql.DB, query string, into map[string]string) {
		if db == nil {
			return
		}
		rows, err := db.Query(query)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var jid, name string
			if rows.Scan(&jid, &name) == nil && strings.TrimSpace(name) != "" {
				into[userPart(jid)] = strings.TrimSpace(name)
			}
		}
	}
	collect(s.session, `SELECT their_jid, COALESCE(NULLIF(full_name,''), NULLIF(first_name,''), NULLIF(business_name,''), push_name, '') FROM whatsmeow_contacts`, names)
	collect(s.db, `SELECT jid, COALESCE(NULLIF(system_name,''), NULLIF(full_name,''), NULLIF(first_name,''), NULLIF(business_name,''), push_name, '') FROM contacts`, names)
	collect(s.db, `SELECT jid, alias FROM contact_aliases`, names)
	collect(s.session, `SELECT lid, pn FROM whatsmeow_lid_map`, lids)
	s.names, s.lids = names, lids
}

func (s *store) name(jid string) string {
	if s == nil || jid == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadNames()
	user := userPart(jid)
	pn := userPart(s.lids[user])
	if pn != "" && s.names[pn] != "" {
		return s.names[pn]
	}
	if n := s.names[user]; n != "" {
		return n
	}
	if pn != "" {
		return FormatPhone(pn)
	}
	return ""
}

func (s *store) isSelf(jid string) bool {
	if s == nil || s.self == "" || jid == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadNames()
	user := userPart(jid)
	return user == s.self || userPart(s.lids[user]) == s.self
}

func (s *store) display(jid, fallback string) string {
	if n := s.name(jid); n != "" {
		return n
	}
	if fallback != "" && !strings.Contains(fallback, "@") && !isMostlyDigits(fallback) {
		return fallback
	}
	if jid == "" || strings.HasSuffix(jid, "@lid") {
		return i18n.T("core.unknown")
	}
	return FormatPhone(jid)
}

var mentionPattern = regexp.MustCompile(`@(\d{6,20})\b`)

func (s *store) mentions(text string) (string, []string) {
	if s == nil || !strings.Contains(text, "@") {
		return text, nil
	}
	var names []string
	out := mentionPattern.ReplaceAllStringFunc(text, func(tag string) string {
		user := tag[1:]
		name := s.name(user + "@s.whatsapp.net")
		if name == "" {
			name = s.name(user + "@lid")
		}
		if name == "" || strings.HasPrefix(name, "+") {
			return tag
		}
		names = append(names, name)
		return "@" + name
	})
	return out, names
}

func (s *store) reactions(ctx context.Context, chatJID, onlyMsg string) (map[string][]Reaction, error) {
	q := `SELECT reaction_to_id, COALESCE(reaction_emoji,''), COALESCE(sender_jid,''), COALESCE(sender_name,''), from_me, ts
		FROM messages WHERE chat_jid = ? AND reaction_to_id <> ''`
	args := []any{chatJID}
	if onlyMsg != "" {
		q += ` AND reaction_to_id = ?`
		args = append(args, onlyMsg)
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY ts, rowid`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]Reaction{}
	for rows.Next() {
		var target, emoji, jid, name string
		var fromMe bool
		var ts int64
		if err := rows.Scan(&target, &emoji, &jid, &name, &fromMe, &ts); err != nil {
			return nil, err
		}
		out[target] = applyReaction(out[target], Reaction{Emoji: emoji, Sender: s.display(jid, name), SenderJID: jid, FromMe: fromMe, At: time.Unix(ts, 0)})
	}
	return out, rows.Err()
}

func applyReaction(list []Reaction, r Reaction) []Reaction {
	if r.FromMe {
		r.Sender = i18n.T("core.you")
	}
	for i, old := range list {
		if old.FromMe == r.FromMe && (r.FromMe || userPart(old.SenderJID) == userPart(r.SenderJID)) {
			list = append(list[:i:i], list[i+1:]...)
			break
		}
	}
	if r.Emoji == "" {
		return list
	}
	return append(list, r)
}

func (s *store) detail(ctx context.Context, chatJID, msgID string) (Detail, error) {
	d := Detail{MsgID: msgID}
	reactions, err := s.reactions(ctx, chatJID, msgID)
	if err != nil {
		return d, err
	}
	d.Reactions = reactions[msgID]
	rows, err := s.db.QueryContext(ctx, `SELECT recipient_jid, status, ts FROM message_receipts WHERE chat_jid = ? AND msg_id = ? ORDER BY ts`, chatJID, msgID)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var jid, status string
		var ts int64
		if err := rows.Scan(&jid, &status, &ts); err != nil {
			return d, err
		}
		if s.isSelf(jid) {
			continue
		}
		r := Receipt{Name: s.display(jid, ""), JID: jid, At: time.Unix(ts, 0)}
		if status == "delivered" {
			d.Delivered = append(d.Delivered, r)
		} else {
			d.ReadBy = append(d.ReadBy, r)
		}
	}
	if err := rows.Err(); err != nil {
		return d, err
	}
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM message_edit_history WHERE chat_jid = ? AND msg_id = ?`, chatJID, msgID).Scan(&d.Edits)
	return d, nil
}

func (s *store) count(ctx context.Context, query string, args ...any) int {
	n := 0
	_ = s.db.QueryRowContext(ctx, query, args...).Scan(&n)
	return n
}

func (s *store) memberCount(ctx context.Context, jid string) int {
	return s.count(ctx, `SELECT COUNT(*) FROM group_participants WHERE group_jid = ?`, jid)
}

func (s *store) members(ctx context.Context, jid string) []Member {
	rows, err := s.db.QueryContext(ctx, `SELECT user_jid, COALESCE(role,'') FROM group_participants WHERE group_jid = ?`, jid)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var user, role string
		if rows.Scan(&user, &role) != nil {
			break
		}
		name := s.display(user, "")
		if s.isSelf(user) {
			name = i18n.T("core.you")
		}
		out = append(out, Member{Name: name, JID: user, Admin: role == "admin" || role == "superadmin"})
	}
	return out
}

func tick(fromMe bool, delivered, read, members int, group bool) Tick {
	switch {
	case !fromMe:
		return TickNone
	case read > 0 && (!group || (members > 1 && read >= members-1)):
		return TickRead
	case delivered > 0 || read > 0:
		return TickDelivered
	}
	return TickSent
}

func (s *store) preview(ctx context.Context, c *Chat) {
	var id, jid, name, text, media, caption, file, reaction string
	var fromMe, revoked bool
	err := s.db.QueryRowContext(ctx, `SELECT msg_id, COALESCE(sender_jid,''), COALESCE(sender_name,''), from_me, COALESCE(text,''), COALESCE(media_type,''),
		COALESCE(media_caption,''), COALESCE(filename,''), COALESCE(reaction_emoji,''), revoked
		FROM messages WHERE chat_jid = ? AND deleted_for_me = 0 AND (COALESCE(reaction_to_id,'') = '' OR reaction_emoji <> '')
		ORDER BY ts DESC, rowid DESC LIMIT 1`, c.JID).
		Scan(&id, &jid, &name, &fromMe, &text, &media, &caption, &file, &reaction, &revoked)
	if err != nil {
		return
	}
	if caption != "" {
		text = caption
	}
	switch {
	case revoked:
		text = i18n.T("core.deleted")
	case reaction != "" && fromMe:
		text = i18n.T("core.reacted_you", reaction)
	case reaction != "":
		text = i18n.T("core.reacted", reaction)
	default:
		text = describe(media, cleanText(media, text), file)
	}
	c.LastPreview = strings.Join(strings.Fields(text), " ")
	c.LastFromMe = fromMe
	if c.Kind == "group" {
		c.LastSender = i18n.T("core.you")
		if !fromMe {
			c.LastSender, _, _ = strings.Cut(s.display(jid, name), " ")
		}
	}
	if fromMe && reaction == "" {
		var delivered, read, members int
		_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(status = 'delivered'),0), COALESCE(SUM(status <> 'delivered'),0)
			FROM message_receipts WHERE chat_jid = ? AND msg_id = ?`, c.JID, id).Scan(&delivered, &read)
		if c.Kind == "group" {
			members = s.memberCount(ctx, c.JID)
		}
		c.LastTick = tick(true, delivered, read, members, c.Kind == "group")
	}
}

func (s *store) location(ctx context.Context, chatJID, msgID string) *Location {
	var l Location
	err := s.db.QueryRowContext(ctx, `SELECT latitude, longitude, COALESCE(name,''), COALESCE(address,'') FROM message_locations
		WHERE chat_jid = ? AND msg_id = ?`, chatJID, msgID).Scan(&l.Lat, &l.Lng, &l.Name, &l.Address)
	if err != nil {
		return nil
	}
	return &l
}

func (s *store) polls(ctx context.Context, chatJID string) map[string]*Poll {
	rows, err := s.db.QueryContext(ctx, `SELECT msg_id, question, options_json, selectable_count FROM polls WHERE chat_jid = ?`, chatJID)
	if err != nil {
		return nil
	}
	out := map[string]*Poll{}
	for rows.Next() {
		var id, question, raw string
		var selectable int
		if rows.Scan(&id, &question, &raw, &selectable) != nil {
			break
		}
		p := &Poll{Question: question, Selectable: selectable}
		for _, o := range stringList(raw) {
			p.Options = append(p.Options, PollOption{Text: o})
		}
		out[id] = p
	}
	_ = rows.Close()
	if len(out) == 0 {
		return out
	}
	votes, err := s.db.QueryContext(ctx, `SELECT poll_msg_id, voter_jid, selected_options_json FROM poll_votes WHERE chat_jid = ?`, chatJID)
	if err != nil {
		return out
	}
	defer votes.Close()
	for votes.Next() {
		var id, voter, raw string
		if votes.Scan(&id, &voter, &raw) != nil {
			break
		}
		p := out[id]
		if p == nil {
			continue
		}
		mine, who := s.isSelf(voter), s.display(voter, "")
		if mine {
			who = i18n.T("core.you")
		}
		for _, chosen := range stringList(raw) {
			for i := range p.Options {
				if p.Options[i].Text == chosen {
					p.Options[i].Voters = append(p.Options[i].Voters, who)
					p.Options[i].Mine = p.Options[i].Mine || mine
				}
			}
		}
	}
	return out
}

func stringList(raw string) []string {
	var items []any
	if json.Unmarshal([]byte(raw), &items) != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		switch v := it.(type) {
		case string:
			out = append(out, v)
		case map[string]any:
			out = append(out, firstString(v, "name", "Name", "text", "option"))
		}
	}
	return out
}

func (s *store) fileSizes(ctx context.Context, chatJID string, since time.Time) map[string]int64 {
	rows, err := s.db.QueryContext(ctx, `SELECT msg_id, file_length FROM messages WHERE chat_jid = ? AND ts >= ? AND file_length > 0`, chatJID, since.Unix())
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var n int64
		if rows.Scan(&id, &n) == nil {
			out[id] = n
		}
	}
	return out
}

func (s *store) watch(ctx context.Context, changed func()) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return
	}
	defer conn.Close()
	var last int64
	t := time.NewTicker(400 * time.Millisecond)
	defer t.Stop()
	for {
		var v int64
		if conn.QueryRowContext(ctx, `PRAGMA data_version`).Scan(&v) == nil {
			if last != 0 && v != last {
				changed()
			}
			last = v
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
