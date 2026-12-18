package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

type Release struct {
	Tag, ArchiveURL, ChecksumsURL string
}

type source struct {
	api, downloads string
}

var github = source{
	api:       "https://api.github.com/repos/cinarxdev/whatsapp-tui/releases/latest",
	downloads: "https://github.com/cinarxdev/whatsapp-tui/releases/download/",
}

func archiveName() string {
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	return "watui_" + runtime.GOOS + "_" + runtime.GOARCH + ext
}

func (s source) release(tag string) Release {
	base := s.downloads + tag + "/"
	return Release{Tag: tag, ArchiveURL: base + archiveName(), ChecksumsURL: base + "checksums.txt"}
}

func FromTag(tag string) Release {
	if _, ok := parse(tag); !ok {
		return Release{}
	}
	return github.release(tag)
}

func (s source) validate(rel Release) error {
	if _, ok := parse(rel.Tag); !ok {
		return ErrTag
	}
	if rel != s.release(rel.Tag) {
		return ErrAsset
	}
	return nil
}

func get(ctx context.Context, url string, timeout time.Duration) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "watui/"+current(ctx))
	req.Header.Set("Accept", "application/vnd.github+json")
	client := http.Client{Timeout: timeout, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if next.URL.Scheme != "https" || len(via) >= 10 {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("update.request"), err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, errors.New(i18n.T("update.http", resp.StatusCode))
	}
	return resp, nil
}

func readSmall(ctx context.Context, url string) ([]byte, error) {
	resp, err := get(ctx, url, 10*time.Second)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if len(data) > limit {
		return nil, ErrSize
	}
	return data, err
}

func Latest(ctx context.Context) (Release, error) {
	return github.latest(ctx)
}

func (s source) latest(ctx context.Context) (Release, error) {
	data, err := readSmall(ctx, s.api)
	if err != nil {
		return Release{}, err
	}
	var result struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return Release{}, ErrTag
	}
	rel := Release{Tag: result.Tag}
	for _, asset := range result.Assets {
		switch asset.Name {
		case archiveName():
			rel.ArchiveURL = asset.URL
		case "checksums.txt":
			rel.ChecksumsURL = asset.URL
		}
	}
	if err := s.validate(rel); err != nil {
		return Release{}, err
	}
	return rel, nil
}
