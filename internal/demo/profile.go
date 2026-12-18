package demo

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func containsLink(m wacli.Message) bool {
	text := strings.ToLower(m.Text)
	return strings.Contains(text, "http://") || strings.Contains(text, "https://")
}

func (a *account) ListMedia(_ context.Context, jid string, limit, offset int) ([]wacli.Message, error) {
	all := a.filter(limit+offset, func(m wacli.Message) bool {
		if m.ChatJID != jid || m.Revoked {
			return false
		}
		switch m.MediaType {
		case wacli.MediaImage, wacli.MediaVideo, wacli.MediaGIF, wacli.MediaDocument, wacli.MediaAudio:
			return true
		}
		return containsLink(m)
	})
	return all[min(offset, len(all)):], nil
}

func (a *account) ChatInfo(ctx context.Context, jid, kind string) (wacli.ChatInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := wacli.ChatInfo{JID: jid, Name: a.people[jid], Kind: kind}
	if c := a.chat(jid); c != nil {
		p.Name, p.Pinned, p.Archived, p.Muted = c.Name, c.Pinned, c.Archived, c.Muted
		if p.Muted {
			p.MutedUntil = time.Now().Add(8 * time.Hour)
		}
	} else if p.Name == "" {
		return p, errors.New(i18n.T("ui.infoFailed"))
	}
	list := a.msgs[jid]
	p.Messages = len(list)
	if len(list) > 0 {
		p.FirstMessage = list[0].Timestamp
	}
	for i := len(list) - 1; i >= 0; i-- {
		m := list[i]
		if m.FromMe {
			p.Mine++
		} else {
			p.Theirs++
		}
		if m.Starred {
			p.Starred++
		}
		if m.Revoked {
			continue
		}
		if containsLink(m) {
			p.Media.Links++
		}
		switch m.MediaType {
		case wacli.MediaImage:
			p.Media.Photos++
		case wacli.MediaVideo, wacli.MediaGIF:
			p.Media.Videos++
		case wacli.MediaAudio:
			p.Media.Audio++
		case wacli.MediaDocument:
			p.Media.Documents++
		}
		if m.LocalPath == "" {
			m.LocalPath = a.files[m.ID]
		}
		if (m.MediaType == wacli.MediaImage || m.MediaType == wacli.MediaVideo) && m.LocalPath != "" && len(p.Media.Recent) < 8 {
			p.Media.Recent = append(p.Media.Recent, m)
		}
	}
	calls, _ := a.ListCalls(ctx, 100)
	p.AddCalls(calls)
	switch kind {
	case "group":
		p.Created = time.Now().AddDate(-1, -2, 0)
		p.Owner = a.people[deniz]
		p.MyRole = "member"
		p.AdminCount = 1
		p.Members = []wacli.Member{
			{Name: a.people[self], JID: self, Self: true},
			{Name: a.people[deniz], JID: deniz, Admin: true, Label: l("Tasarım", "Design")},
			{Name: a.people[ece], JID: ece, Label: l("Editör", "Editor")},
			{Name: a.people[mert], JID: mert},
			{Name: a.people[selin], JID: selin},
		}
		if jid == ekip {
			p.Community = l("Tasarım Atölyesi", "Design Workshop")
			p.Labels = []string{l("İş", "Work")}
		} else {
			p.MyRole = "admin"
			p.AdminCount++
			p.Members[0].Admin = true
			p.Members[1].Label = l("Kaptan", "Captain")
			p.Members[2].Label = ""
		}
	case "dm":
		p.Phone = wacli.FormatPhone(jid)
		p.LID = strings.Split(jid, "@")[0] + "@lid"
		p.AlternateJID = p.LID
		p.SavedName = p.Name
		p.PushName = strings.Fields(p.Name)[0]
		switch jid {
		case deniz, ece, mert, selin:
			for _, id := range []string{ekip, saha} {
				p.CommonGroups = append(p.CommonGroups, wacli.CommonGroup{JID: id, Name: a.chat(id).Name, Members: 5})
			}
		}
		if jid == deniz {
			p.About = l("Çalışıyorum, sonra döneceğim", "Busy at work")
			p.BusinessName = "Aksoy Design"
			p.Business = wacli.BusinessInfo{Description: l("Kitap kapakları ve illüstrasyon", "Book covers and illustration"), Category: l("Grafik tasarım", "Graphic design"), Address: "Moda, İstanbul", Email: "deniz@example.com", Website: "https://example.com/aksoy"}
			p.Note = l("Kitap ödünç verir", "Lends books")
			p.Tags = []string{l("Tasarım", "Design"), l("Kitap kulübü", "Book club")}
			p.Labels = []string{l("İş", "Work"), l("Arkadaşlar", "Friends")}
			p.StatusCount = 2
			p.LastStatus = wacli.Message{Timestamp: time.Now().Add(-3 * time.Hour), Text: l("Günaydın", "Good morning")}
		}
	}
	return p, nil
}
