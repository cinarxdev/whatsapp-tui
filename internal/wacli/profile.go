package wacli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

func (c *Client) LocalChatInfo(ctx context.Context, jid, kind string) (ChatInfo, error) {
	s := c.extras()
	if s == nil {
		return ChatInfo{}, errors.New(i18n.T("core.no_db_detail"))
	}
	return s.profile(ctx, jid, kind), ctx.Err()
}

func (c *Client) ChatInfo(ctx context.Context, jid, kind string) (ChatInfo, error) {
	info, err := c.LocalChatInfo(ctx, jid, kind)
	if err == nil {
		info = c.LiveChatInfo(ctx, info)
	}
	return info, err
}

func (c *Client) ListMedia(ctx context.Context, jid string, limit, offset int) ([]Message, error) {
	s := c.extras()
	if s == nil {
		return nil, errors.New(i18n.T("core.no_db_detail"))
	}
	return s.mediaPage(ctx, jid, limit, offset)
}

func (c *Client) profileData(ctx context.Context, jid, command string) json.RawMessage {
	key := command + ":" + jid
	c.mu.Lock()
	raw, ok := c.profiles[key]
	c.mu.Unlock()
	if ok {
		return raw
	}
	raw, err := c.run(ctx, "profile", command, "--jid", jid)
	if err != nil {
		return nil
	}
	c.mu.Lock()
	if c.profiles == nil {
		c.profiles = make(map[string]json.RawMessage)
	}
	c.profiles[key] = raw
	c.mu.Unlock()
	return raw
}

func (c *Client) LiveChatInfo(ctx context.Context, info ChatInfo) ChatInfo {
	if info.Kind != "dm" && info.Kind != "group" {
		return info
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	var about, business json.RawMessage
	if info.Kind == "dm" {
		jid := info.JID
		if strings.HasSuffix(info.AlternateJID, "@s.whatsapp.net") {
			jid = info.AlternateJID
		}
		wg.Go(func() { about = c.profileData(ctx, jid, "get-about") })
		wg.Go(func() { business = c.profileData(ctx, jid, "business") })
	}
	calls, _ := c.ListCalls(ctx, 1000)
	info.AddCalls(calls)
	wg.Wait()
	applyProfileData(&info, about, business)
	return info
}

func applyProfileData(p *ChatInfo, about, business json.RawMessage) {
	var obj map[string]any
	if json.Unmarshal(about, &obj) == nil {
		p.About = firstString(obj, "about", "About", "status", "Status", "text")
	} else {
		_ = json.Unmarshal(about, &p.About)
	}
	obj = nil
	if json.Unmarshal(business, &obj) != nil {
		return
	}
	for _, key := range []string{"business", "profile", "business_profile", "BusinessProfile", "profile_options", "ProfileOptions"} {
		if nested, ok := obj[key].(map[string]any); ok {
			for k, v := range nested {
				obj[k] = v
			}
		}
	}
	if name := firstString(obj, "business_name", "BusinessName", "name", "Name"); name != "" {
		p.BusinessName = name
	}
	p.Business = BusinessInfo{
		Description: firstString(obj, "description", "Description", "business_description"),
		Address:     firstString(obj, "address", "Address"),
		Email:       firstString(obj, "email", "Email"),
		Website:     firstString(obj, "website", "Website", "url", "URL"),
		Category:    firstString(obj, "category", "Category"),
	}
	for _, key := range []string{"categories", "Categories", "websites", "Websites"} {
		list, _ := obj[key].([]any)
		var values []string
		for _, v := range list {
			name, _ := v.(string)
			if entry, ok := v.(map[string]any); ok {
				name = firstString(entry, "name", "Name", "url", "URL")
			}
			if name != "" {
				values = append(values, name)
			}
		}
		if len(values) > 0 {
			if strings.EqualFold(key, "categories") {
				p.Business.Category = strings.Join(values, ", ")
			} else {
				p.Business.Website = strings.Join(values, ", ")
			}
		}
	}
}
