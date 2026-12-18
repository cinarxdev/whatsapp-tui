package wacli

import (
	"context"
	"database/sql"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

func (s *store) alternate(jid string) string {
	if s == nil || jid == "" || kindOf(jid) != "dm" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadNames()
	user := userPart(jid)
	if strings.HasSuffix(jid, "@lid") {
		if pn := userPart(s.lids[user]); pn != "" {
			return pn + "@s.whatsapp.net"
		}
	} else if lid := s.reverse[user]; lid != "" {
		return lid + "@lid"
	}
	return ""
}

func (s *store) profile(ctx context.Context, jid, kind string) ChatInfo {
	info := ChatInfo{JID: jid, Kind: kind, AlternateJID: s.alternate(jid)}
	alt := info.AlternateJID
	var until int64
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(name,''),COALESCE(muted_until,0),COALESCE(pinned,0),COALESCE(archived,0)
		FROM chats WHERE jid IN (?,?) ORDER BY jid=? DESC LIMIT 1`, jid, alt, jid).Scan(&info.Name, &until, &info.Pinned, &info.Archived)
	now := time.Now()
	info.Muted = until < 0 || until > now.Unix()
	if info.Muted && until > 0 {
		info.MutedUntil = time.Unix(until, 0)
	}
	info.Labels = s.profileStrings(ctx, `SELECT DISTINCT l.name FROM label_associations a JOIN labels l ON l.id=a.label_id
		WHERE a.chat_jid IN (?,?) AND COALESCE(a.msg_id,'')='' AND a.labeled=1 AND l.active=1 AND l.deleted=0
		ORDER BY l.order_index,l.name LIMIT 256`, jid, alt)
	s.stats(ctx, &info)
	switch kind {
	case "dm":
		s.person(ctx, &info, now)
	case "group":
		s.group(ctx, &info)
	}
	return info
}

func (s *store) profileStrings(ctx context.Context, q string, args ...any) []string {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var value string
		if rows.Scan(&value) == nil && strings.TrimSpace(value) != "" {
			out = append(out, value)
		}
	}
	return out
}

func (s *store) person(ctx context.Context, p *ChatInfo, now time.Time) {
	jid, alt := p.JID, p.AlternateJID
	var phone, alias string
	for _, id := range []string{jid, alt} {
		if strings.HasSuffix(id, "@lid") {
			p.LID = id
		}
		if strings.HasSuffix(id, "@s.whatsapp.net") {
			phone = id
		}
	}
	fill := func(dst *string, value string) {
		if *dst == "" {
			*dst = strings.TrimSpace(value)
		}
	}
	contacts := func(db *sql.DB, q string) {
		if db == nil {
			return
		}
		rows, err := db.QueryContext(ctx, q, jid, alt)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var saved, push, business, number string
			if rows.Scan(&saved, &push, &business, &number) == nil {
				fill(&p.SavedName, saved)
				fill(&p.PushName, push)
				fill(&p.BusinessName, business)
				fill(&phone, number)
			}
		}
	}
	contacts(s.db, `SELECT COALESCE(NULLIF(system_name,''),NULLIF(full_name,''),first_name,''),COALESCE(push_name,''),COALESCE(business_name,''),COALESCE(phone,'')
		FROM contacts WHERE jid IN (?,?) ORDER BY jid DESC LIMIT 2`)
	contacts(s.session, `SELECT COALESCE(NULLIF(full_name,''),first_name,''),COALESCE(push_name,''),COALESCE(business_name,''),''
		FROM whatsmeow_contacts WHERE their_jid IN (?,?) ORDER BY their_jid DESC LIMIT 2`)
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(NULLIF(alias,'')),''),COALESCE(MAX(NULLIF(notes,'')),'') FROM contact_aliases WHERE jid IN (?,?)`, jid, alt).Scan(&alias, &p.Note)
	if alias != "" {
		p.SavedName = alias
	}
	p.Phone = FormatPhone(phone)
	name := p.Name
	p.Name = ""
	for _, n := range []string{p.SavedName, p.BusinessName, p.PushName, name, p.Phone} {
		if !strings.Contains(n, "@") {
			fill(&p.Name, n)
		}
	}
	p.Tags = s.profileStrings(ctx, `SELECT DISTINCT tag FROM contact_tags WHERE jid IN (?,?) ORDER BY tag LIMIT 256`, jid, alt)
	var ts int64
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) OVER (),msg_id,ts,COALESCE(NULLIF(text,''),media_caption,''),COALESCE(media_type,'')
		FROM status_messages WHERE sender_jid IN (?,?) AND ts>? AND ts<=? ORDER BY ts DESC,msg_id DESC LIMIT 1`, jid, alt, now.Add(-24*time.Hour).Unix(), now.Unix()).Scan(
		&p.StatusCount, &p.LastStatus.ID, &ts, &p.LastStatus.Text, &p.LastStatus.MediaType)
	if ts > 0 {
		p.LastStatus.Timestamp = time.Unix(ts, 0)
	}
	if s.self == "" || s.isSelf(jid) {
		return
	}
	me := s.self + "@s.whatsapp.net"
	s.mu.Lock()
	if s.lids[s.self] != "" {
		me = s.self + "@lid"
	}
	s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `SELECT g.jid,COALESCE(NULLIF(g.name,''),c.name,''),
		(SELECT COUNT(*) FROM group_participants n WHERE n.group_jid=g.jid)
		FROM groups g LEFT JOIN chats c ON c.jid=g.jid
		WHERE g.left_at IS NULL AND g.jid IN (SELECT group_jid FROM group_participants WHERE user_jid IN (?,?))
		AND EXISTS (SELECT 1 FROM group_participants m WHERE m.group_jid=g.jid AND m.user_jid IN (?,?))
		ORDER BY c.last_message_ts DESC,g.jid LIMIT 1024`, jid, alt, me, s.alternate(me))
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var g CommonGroup
		if rows.Scan(&g.JID, &g.Name, &g.Members) == nil {
			p.CommonGroups = append(p.CommonGroups, g)
		}
	}
}

func (s *store) group(ctx context.Context, p *ChatInfo) {
	var created int64
	var name, owner string
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(g.name,''),COALESCE(g.created_ts,0),COALESCE(g.owner_jid,''),COALESCE(parent.name,'')
		FROM groups g LEFT JOIN groups parent ON parent.jid=g.linked_parent_jid WHERE g.jid=?`, p.JID).Scan(&name, &created, &owner, &p.Community)
	if name != "" {
		p.Name = name
	}
	if created > 0 {
		p.Created = time.Unix(created, 0)
	}
	if owner != "" {
		p.Owner = s.display(owner, "")
		if s.isSelf(owner) {
			p.Owner = i18n.T("core.you")
		}
	}
	labels := map[string]string{}
	if rows, err := s.db.QueryContext(ctx, `SELECT user_jid,label FROM group_member_labels WHERE group_jid=? LIMIT 4096`, p.JID); err == nil {
		for rows.Next() {
			var id, label string
			if rows.Scan(&id, &label) == nil {
				labels[id] = label
			}
		}
		rows.Close()
	}
	rows, err := s.db.QueryContext(ctx, `SELECT user_jid,COALESCE(role,'') FROM group_participants WHERE group_jid=? LIMIT 4096`, p.JID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var u Member
		var role string
		if rows.Scan(&u.JID, &role) != nil {
			continue
		}
		u.AlternateJID = s.alternate(u.JID)
		u.Label = labels[u.JID]
		if u.Label == "" {
			u.Label = labels[u.AlternateJID]
		}
		u.Name = s.display(u.JID, "")
		u.Self = s.isSelf(u.JID)
		if u.Self {
			u.Name = i18n.T("core.you")
			p.MyRole = role
			if p.MyRole == "" {
				p.MyRole = "member"
			}
		}
		u.Admin = role == "admin" || role == "superadmin"
		if u.Admin {
			p.AdminCount++
		}
		p.Members = append(p.Members, u)
	}
	sort.SliceStable(p.Members, func(i, j int) bool {
		a, b := p.Members[i], p.Members[j]
		if a.Self != b.Self {
			return a.Self
		}
		if a.Admin != b.Admin {
			return a.Admin
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
}

const profileMessages = ` FROM messages WHERE chat_jid IN (?,?) AND COALESCE(reaction_to_id,'')='' AND COALESCE(deleted_for_me,0)=0`
const hasLink = `(text LIKE '%http://%' OR text LIKE '%https://%')`
const sharedTypes = `media_type IN ('image','video','gif','audio','ptt','voice','document')`

func (s *store) stats(ctx context.Context, p *ChatInfo) {
	var ts int64
	a := &p.Media
	star := "0"
	if s.count(ctx, `SELECT COUNT(*) FROM pragma_table_info('messages') WHERE name='starred'`) > 0 {
		star = "starred"
	}
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(MIN(ts),0),COUNT(*) FILTER (WHERE from_me=1),
		COUNT(*) FILTER (WHERE `+star+`=1),COUNT(*) FILTER (WHERE COALESCE(revoked,0)=0 AND media_type='image'),
		COUNT(*) FILTER (WHERE COALESCE(revoked,0)=0 AND media_type IN ('video','gif')),
		COUNT(*) FILTER (WHERE COALESCE(revoked,0)=0 AND media_type='document'),
		COUNT(*) FILTER (WHERE COALESCE(revoked,0)=0 AND media_type IN ('audio','ptt','voice')),
		COUNT(*) FILTER (WHERE COALESCE(revoked,0)=0 AND `+hasLink+`)`+profileMessages, p.JID, p.AlternateJID).Scan(&p.Messages, &ts, &p.Mine, &p.Starred, &a.Photos, &a.Videos, &a.Documents, &a.Audio, &a.Links)
	p.Theirs = p.Messages - p.Mine
	if ts > 0 {
		p.FirstMessage = time.Unix(ts, 0)
	}
	if a.Photos+a.Videos == 0 {
		return
	}
	rows, err := s.db.QueryContext(ctx, `SELECT chat_jid,msg_id,ts,media_type,local_path`+profileMessages+`
		AND COALESCE(revoked,0)=0 AND media_type IN ('image','video','gif') AND local_path<>'' ORDER BY ts DESC,rowid DESC LIMIT 64`, p.JID, p.AlternateJID)
	if err != nil {
		return
	}
	defer rows.Close()
	for len(a.Recent) < 8 && rows.Next() {
		var v Message
		if rows.Scan(&v.ChatJID, &v.ID, &ts, &v.MediaType, &v.LocalPath) != nil {
			continue
		}
		if f, err := os.Stat(v.LocalPath); err == nil && f.Mode().IsRegular() {
			v.Timestamp = time.Unix(ts, 0)
			a.Recent = append(a.Recent, v)
		}
	}
}

func (s *store) mediaPage(ctx context.Context, jid string, limit, offset int) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT chat_jid,msg_id,ts,COALESCE(media_type,''),COALESCE(NULLIF(media_caption,''),text,''),COALESCE(filename,'')`+profileMessages+`
		AND COALESCE(revoked,0)=0 AND (`+sharedTypes+` OR `+hasLink+`) ORDER BY ts DESC,rowid DESC LIMIT ? OFFSET ?`, jid, s.alternate(jid), min(501, max(1, limit)), max(0, offset))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var v Message
		var ts int64
		if err := rows.Scan(&v.ChatJID, &v.ID, &ts, &v.MediaType, &v.Text, &v.Filename); err != nil {
			return nil, err
		}
		v.Timestamp = time.Unix(ts, 0)
		if v.MediaType == "ptt" || v.MediaType == "voice" {
			v.MediaType = MediaAudio
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
