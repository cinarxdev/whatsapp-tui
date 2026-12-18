package tui

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/settings"
)

type savedDraft struct {
	Text string `json:"text"`
	Tags []tag  `json:"tags,omitempty"`
}

type draftStore struct {
	mu        sync.Mutex
	writer    sync.Mutex
	prefix    string
	path      string
	values    map[string]savedDraft
	timer     *time.Timer
	lastWrite time.Time
	dirty     bool
}

func (m *Model) loadDrafts(account string) {
	if m.disk != nil {
		return
	}
	p, err := settings.Path()
	if err != nil {
		return
	}
	d := &draftStore{path: filepath.Join(filepath.Dir(p), "drafts.json"), values: make(map[string]savedDraft)}
	if account != "" {
		d.prefix = account + "\x00"
	}
	raw, err := os.ReadFile(d.path)
	if err != nil && !os.IsNotExist(err) {
		return
	}
	if err == nil && (json.Unmarshal(raw, &d.values) != nil || d.values == nil) {
		return
	}
	m.disk = d
	for key, v := range d.values {
		id, ok := strings.CutPrefix(key, d.prefix)
		if !ok || strings.ContainsRune(id, 0) {
			continue
		}
		text := clean(v.Text)
		item := draft{input: text, cursor: len(text)}
		last := 0
		for _, t := range v.Tags {
			if t.Start >= last && t.Start < len(text) && t.Name != "" && strings.HasPrefix(text[t.Start:], "@"+t.Name) && t.user() != "" && clean(t.JID) == t.JID {
				item.tags = append(item.tags, t)
				last = t.end()
			}
		}
		m.drafts[id] = item
	}
}

func (m *Model) trackDraft() {
	if m.disk == nil || m.chat.JID == "" || m.edit.ID != "" {
		return
	}
	d := m.disk
	d.mu.Lock()
	defer d.mu.Unlock()
	id := d.prefix + m.chat.JID
	old := d.values[id]
	if old.Text == m.input && slices.Equal(old.Tags, m.tags) {
		return
	}
	if m.input == "" {
		delete(d.values, id)
	} else {
		d.values[id] = savedDraft{m.input, slices.Clone(m.tags)}
	}
	d.dirty = true
	if d.timer == nil {
		d.timer = time.AfterFunc(time.Second, d.flush)
	}
}

func (d *draftStore) flush() {
	d.writer.Lock()
	defer d.writer.Unlock()
	d.mu.Lock()
	if !d.dirty {
		d.mu.Unlock()
		return
	}
	values := maps.Clone(d.values)
	d.dirty = false
	d.timer = nil
	d.mu.Unlock()
	time.Sleep(time.Until(d.lastWrite.Add(time.Second)))
	if writeJSON(d.path, values) {
		d.lastWrite = time.Now()
	} else {
		d.mu.Lock()
		d.dirty = true
		d.mu.Unlock()
	}
}

func writeJSON(path string, values any) bool {
	data, err := json.Marshal(values)
	if err != nil || os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return false
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".watui-*")
	if err != nil {
		return false
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if tmp.Close() != nil || err != nil {
		return false
	}
	return os.Rename(tmp.Name(), path) == nil
}

func (d *draftStore) close() {
	d.mu.Lock()
	if d.timer != nil {
		d.timer.Stop()
	}
	d.mu.Unlock()
	d.flush()
}

func (m *Model) previewDraft(id string) string {
	v := m.drafts[id]
	if i := m.paneIndex(id); i >= 0 {
		v = m.panes[i].draft
	}
	if v.beforeEdit != nil {
		v = *v.beforeEdit
	}
	return single(v.input)
}
