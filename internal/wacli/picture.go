package wacli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

type pictures struct {
	mu      sync.Mutex
	dir     string
	checked map[string]pictureRecord
	loaded  bool
}

type pictureRecord struct {
	ID      string    `json:"id"`
	Checked time.Time `json:"checked"`
}

const pictureTTL = 24 * time.Hour

func (p *pictures) index() string { return filepath.Join(p.dir, "index.json") }

func (p *pictures) load() {
	if p.loaded {
		return
	}
	p.loaded = true
	p.checked = map[string]pictureRecord{}
	if raw, err := os.ReadFile(p.index()); err == nil {
		_ = json.Unmarshal(raw, &p.checked)
	}
}

func (p *pictures) save() {
	raw, err := json.Marshal(p.checked)
	if err == nil && os.MkdirAll(p.dir, 0o700) == nil {
		tmp := p.index() + ".tmp"
		if os.WriteFile(tmp, raw, 0o600) == nil {
			_ = os.Rename(tmp, p.index())
		}
	}
}

func (p *pictures) file(key, id string) string {
	return filepath.Join(p.dir, key+"-"+id+".jpg")
}

var pictureCache = sync.OnceValue(func() *pictures {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return &pictures{dir: filepath.Join(dir, "whatsapp-tui", "avatars")}
})

func (c *Client) ProfilePicture(ctx context.Context, jid string, full bool) (string, error) {
	p := pictureCache()
	size := "small"
	if full {
		size = "full"
	}
	key := strings.NewReplacer("@", "_", ".", "_", ":", "_").Replace(userPart(jid)+"@"+kindOf(jid)) + "-" + size

	p.mu.Lock()
	p.load()
	rec, known := p.checked[key]
	p.mu.Unlock()
	cached := ""
	if known && rec.ID != "" {
		if _, err := os.Stat(p.file(key, rec.ID)); err == nil {
			cached = p.file(key, rec.ID)
		}
	}
	if known && time.Since(rec.Checked) < pictureTTL && (rec.ID == "" || cached != "") {
		return cached, nil
	}

	args := []string{"profile", "picture-info", "--jid", jid}
	if !full {
		args = append(args, "--preview")
	}
	if cached != "" {
		args = append(args, "--existing-id", rec.ID)
	}
	ask, cancel := context.WithTimeout(ctx, 12*time.Second)
	data, err := c.run(ask, args...)
	cancel()
	record := func(id string) {
		p.mu.Lock()
		p.checked[key] = pictureRecord{ID: id, Checked: time.Now()}
		p.save()
		p.mu.Unlock()
	}
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "not set") || strings.Contains(msg, "not-authorized") || strings.Contains(msg, "not found") || strings.Contains(msg, "no profile picture") {
			record("")
			return "", nil
		}
		return cached, err
	}
	var info struct {
		ID        string `json:"id"`
		URL       string `json:"url"`
		Unchanged bool   `json:"unchanged"`
	}
	_ = json.Unmarshal(data, &info)
	if info.Unchanged && cached != "" {
		record(rec.ID)
		return cached, nil
	}
	if info.ID == "" || info.URL == "" {
		record("")
		return "", nil
	}
	path := p.file(key, info.ID)
	if err := download(ctx, info.URL, path); err != nil {
		return cached, err
	}
	if cached != "" && cached != path {
		_ = os.Remove(cached)
	}
	record(info.ID)
	return path, nil
}

func download(ctx context.Context, url, path string) error {
	if !strings.HasPrefix(url, "https://") {
		return errors.New(i18n.T("core.picture_bad_url"))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(i18n.T("core.picture_failed"), resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(resp.Body, 8<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}
