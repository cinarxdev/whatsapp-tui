package tui

import (
	"strconv"
	"strings"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type profileRow struct {
	rect
	kind, label, value, trailing string
	action, jid, key             string
	index, indent                int
	online                       bool
}

type profilePage struct {
	rect
	height        int
	rows, actions []profileRow
	thumbs        []frameKey
}

func (p profilePage) bottom() int { return max(0, p.height-p.h) }

func (p *profilePage) add(r profileRow) {
	if r.h == 0 {
		r.h = 1
	}
	if r.w == 0 {
		r.x, r.w = p.x, p.w
	}
	r.y = p.height
	if r.action != "" {
		r.index = len(p.actions)
		p.actions = append(p.actions, r)
	}
	p.rows = append(p.rows, r)
	p.height += r.h
}

func (p *profilePage) line(kind, text string) {
	if text = profileText(text); text != "" {
		p.add(profileRow{kind: kind, label: text})
	}
}

func (p *profilePage) divider() { p.add(profileRow{kind: "divider"}) }

func profileText(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(clean(text), "\n", " "))
}

func (p *profilePage) field(key, text string) {
	p.countedField(key, text, 0)
}

func (p *profilePage) countedField(key, text string, n int) {
	if text = profileText(text); text == "" {
		return
	}
	label := i18n.T(key)
	indent := min(18, p.w/3)
	if width(label) >= indent {
		indent = width(label) + 1
	}
	var count string
	room := p.w - indent - 2
	if n > 0 {
		count = strconv.Itoa(n)
		room -= width(count) + 3
	}
	for _, line := range wrap(text, room) {
		p.add(profileRow{kind: "field", label: label, value: line, indent: indent, trailing: count})
		label, count = "", ""
	}
}

func (p *profilePage) chips(c wacli.Chat) {
	mute, pin := "ui.mute", "ui.pin"
	if c.Muted {
		mute = "ui.unmute"
	}
	if c.Pinned {
		pin = "ui.unpin"
	}
	var chips []profileRow
	if c.Kind != "channel" && c.Kind != "broadcast" {
		chips = append(chips, profileRow{label: i18n.T("ui.message"), action: "message", key: "1"})
	}
	chips = append(chips, profileRow{label: i18n.T("ui.search"), action: "find", key: "2"}, profileRow{label: i18n.T(mute), action: "mute", key: "3"}, profileRow{label: i18n.T(pin), action: "pin", key: "4"})
	total := -1
	for i := range chips {
		chips[i].w = width(chips[i].label) + 4
		total += chips[i].w + 1
	}
	n := len(chips)
	if total > p.w {
		n = 2
	}
	for len(chips) > 0 {
		line := chips[:min(n, len(chips))]
		space := p.w - len(line) + 1
		for i := range line {
			line[i].w = min(line[i].w, max(1, space/(len(line)-i)))
			space -= line[i].w
		}
		x := p.x + space/2
		for _, chip := range line {
			chip.kind, chip.x = "chip", x
			p.add(chip)
			p.height--
			x += chip.w + 1
		}
		chips = chips[len(line):]
		p.height++
	}
}

func profileDate(d time.Time) string {
	month, _ := dateNames(d.Local())
	return i18n.T("profile.date", d.Local().Day(), month, d.Local().Year())
}

func (m *Model) profileTime(d time.Time) string {
	if d.IsZero() {
		return ""
	}
	date := profileDate(d)
	if sameDay(d, m.now) || sameDay(d, m.now.AddDate(0, 0, -1)) {
		date = day(d, m.now, false)
	}
	return date + " " + d.Local().Format("15:04")
}

func (m *Model) online(jid, alt string) string {
	if state := m.presence[jid].online; state != "" {
		return state
	}
	if alt != "" {
		return m.presence[alt].online
	}
	return ""
}

func (m *Model) prepareProfile() {
	p, r := &m.popup, m.profileArea()
	info, known := m.info[p.scope]
	c := m.profileChat()
	w := max(1, min(84, r.w-4))
	page := profilePage{rect: rect{r.x + (r.w-w)/2, 1, w, max(1, r.h-2)}}
	if pic := m.profilePictureRect(); pic.h > 0 {
		page.height = pic.h
		if r.h >= 28 {
			page.height++
		}
	}
	page.line("title", display(c.Name, c.JID))
	switch c.Kind {
	case "dm":
		phone := info.Phone
		if phone == "" && strings.HasSuffix(c.JID, "@s.whatsapp.net") {
			phone = wacli.FormatPhone(c.JID)
		}
		page.line("sub", phone)
		page.line("presence", m.online(p.scope, info.AlternateJID))
	case "group":
		sub := i18n.T("ui.group")
		if len(info.Members) > 0 {
			sub += "  " + plural("ui.members", len(info.Members))
		}
		page.line("sub", sub)
		created := ""
		if !info.Created.IsZero() {
			created = i18n.T("ui.created", profileDate(info.Created))
		}
		if info.Owner != "" {
			owner := i18n.T("profile.creator") + "  " + single(info.Owner)
			if width(created)+width(owner)+3 > w {
				page.line("sub", created)
				created = owner
			} else {
				created = strings.TrimSpace(created + "   " + owner)
			}
		}
		page.line("sub", created)
		if info.Community != "" {
			page.line("sub", i18n.T("profile.community")+"  "+info.Community)
		}
	case "channel":
		page.line("sub", i18n.T("ui.channel"))
	case "broadcast":
		page.line("sub", i18n.T("core.unnamed_broadcast"))
	}
	page.height++
	page.chips(c)
	if r.h >= 28 {
		page.height++
	}
	if p.profileError && !known {
		page.line("sub", i18n.T("ui.infoFailed"))
	}
	if c.Kind == "dm" {
		page.field("profile.about", info.About)
	}
	if known {
		m.profileShared(&page, info)
		m.profilePeople(&page, info)
		m.profileDetails(&page, info)
	}
	if m.loadingInfo[p.scope] {
		page.line("sub", i18n.T("ui.loading"))
	}
	p.pos = clamp(p.pos, len(page.actions)-1)
	p.scroll = clamp(p.scroll, page.bottom())
	p.page = page
	for _, row := range page.rows {
		if row.kind == "thumbs" && row.end() > p.scroll && row.y < p.scroll+page.h {
			for _, k := range page.thumbs {
				m.renderFrame(k)
			}
		}
	}
}

func (m *Model) profileShared(page *profilePage, i wacli.ChatInfo) {
	a := i.Media
	if a.Total()+i.Starred+i.Calls+i.StatusCount == 0 {
		return
	}
	page.divider()
	if a.Total() > 0 {
		page.add(profileRow{kind: "link", action: "media", label: i18n.T("profile.media"), trailing: strconv.Itoa(a.Total())})
		if len(a.Recent) > 0 {
			h := min(4, max(2, page.h/10))
			w := min(h*4, max(4, (page.w+1)/len(a.Recent)-1))
			for _, v := range a.Recent[:min(len(a.Recent), (page.w+1)/(w+1))] {
				page.thumbs = append(page.thumbs, frameKey{v.LocalPath, w, h, m.t.base})
			}
			if len(page.thumbs) > 0 {
				page.add(profileRow{kind: "thumbs", rect: rect{h: h}, index: len(page.actions) - 1})
			}
		}
		var stats []string
		for _, v := range []struct {
			key string
			n   int
		}{{"photo", a.Photos}, {"video", a.Videos}, {"doc", a.Documents}, {"link", a.Links}, {"audio", a.Audio}} {
			if v.n > 0 {
				stats = append(stats, plural("profile."+v.key, v.n))
			}
		}
		for _, line := range wrap(strings.Join(stats, "   "), page.w-2) {
			page.line("stats", line)
		}
	}
	if i.Starred > 0 {
		page.add(profileRow{kind: "link", action: "stars", label: i18n.T("ui.starred"), trailing: strconv.Itoa(i.Starred)})
	}
	if i.Calls > 0 {
		c := i.LastCall
		desc := i18n.T("ui.incoming")
		if c.Outgoing {
			desc = i18n.T("ui.outgoing")
		}
		if c.Video {
			desc = i18n.T("ui.videoCall", desc)
		}
		if c.Missed {
			desc += "  " + i18n.T("ui.missed")
		}
		if c.Duration > 0 {
			desc += "  " + duration(c.Duration)
		}
		page.countedField("ui.calls", m.profileTime(c.Timestamp)+"   "+desc, i.Calls)
	}
	if i.StatusCount > 0 {
		v := i.LastStatus
		elapsed := m.now.Sub(v.Timestamp)
		updated := i18n.T("profile.justNow")
		switch {
		case elapsed >= 24*time.Hour:
			updated = i18n.T("profile.updated", m.profileTime(v.Timestamp))
		case elapsed >= time.Hour:
			updated = plural("profile.hour", int(elapsed.Hours()))
		case elapsed >= time.Minute:
			updated = plural("profile.minute", int(elapsed.Minutes()))
		}
		if text := single(v.Text); text != "" {
			updated += "   “" + text + "”"
		} else if v.MediaType != "" {
			updated += "   " + wacli.Describe(v)
		}
		page.countedField("profile.status", updated, i.StatusCount)
	}
}

func (m *Model) profilePeople(page *profilePage, i wacli.ChatInfo) {
	if len(i.CommonGroups) > 0 {
		page.divider()
		page.line("section", plural("profile.common", len(i.CommonGroups)))
		for _, g := range i.CommonGroups {
			r := profileRow{kind: "link", action: "group", jid: g.JID, label: display(g.Name, g.JID)}
			if g.Members > 0 {
				r.trailing = plural("ui.members", g.Members)
			}
			if m.s.Avatars {
				r.h = 2
			}
			page.add(r)
		}
	}
	if len(i.Members) == 0 {
		return
	}
	page.divider()
	title := profileRow{kind: "section", label: i18n.T("profile.members", len(i.Members))}
	if i.AdminCount > 0 {
		title.trailing = plural("profile.admin", i.AdminCount)
	}
	page.add(title)
	for _, u := range i.Members {
		r := profileRow{kind: "link", action: "member", jid: u.JID, label: display(u.Name, u.JID), value: single(u.Label)}
		if u.Self {
			r.label = i18n.T("core.you")
		}
		if u.Admin {
			r.trailing = i18n.T("profile.admin")
		}
		r.online = m.online(u.JID, u.AlternateJID) == i18n.T("ui.online")
		if m.s.Avatars || r.value != "" {
			r.h = 2
		}
		page.add(r)
	}
}

func (m *Model) profileDetails(page *profilePage, i wacli.ChatInfo) {
	d := profilePage{rect: page.rect}
	if i.Kind == "dm" {
		if i.PushName != "" {
			d.field("profile.push", "~"+i.PushName)
		}
		d.field("profile.saved", i.SavedName)
		if i.BusinessName != "" {
			d.field("profile.business", i18n.T("profile.account", i.BusinessName))
		}
		d.field("profile.description", i.Business.Description)
		d.field("profile.category", i.Business.Category)
		d.field("profile.address", i.Business.Address)
		d.field("profile.email", i.Business.Email)
		d.field("profile.website", i.Business.Website)
		d.field("profile.lid", strings.TrimSuffix(i.LID, "@lid"))
	}
	if i.MyRole != "" {
		role := "profile.member"
		switch i.MyRole {
		case "admin":
			role = "profile.admin"
		case "superadmin":
			role = "profile.creator"
		}
		d.field("profile.role", i18n.T(role))
	}
	d.field("profile.lists", strings.Join(i.Labels, ", "))
	d.field("profile.tags", strings.Join(i.Tags, ", "))
	d.field("profile.note", i.Note)
	if i.Messages > 0 {
		text := plural("ui.messages", i.Messages)
		if !i.FirstMessage.IsZero() {
			text = i18n.T("profile.since", profileDate(i.FirstMessage), text)
		}
		if i.Kind == "dm" || i.Kind == "group" {
			text += "  (" + i18n.T("profile.mine", i.Mine) + ", " + i18n.T("profile.theirs", i.Theirs) + ")"
		}
		d.field("ui.chat", text)
	}
	var flags []string
	if i.Muted {
		label := i18n.T("profile.muted")
		if !i.MutedUntil.IsZero() {
			label = i18n.T("profile.until", m.profileTime(i.MutedUntil))
		}
		flags = append(flags, label)
	}
	if i.Pinned {
		flags = append(flags, i18n.T("profile.pinned"))
	}
	if i.Archived {
		flags = append(flags, i18n.T("profile.archived"))
	}
	if len(flags) > 0 {
		for _, line := range wrap(strings.Join(flags, "   "), d.w-2) {
			d.line("stats", line)
		}
	}
	if len(d.rows) > 0 {
		page.divider()
		page.line("section", i18n.T("profile.details"))
		for _, r := range d.rows {
			page.add(r)
		}
	}
}
