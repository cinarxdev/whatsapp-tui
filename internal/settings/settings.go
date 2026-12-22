package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type MotionLevel string

const (
	MotionOff    MotionLevel = "off"
	MotionLow    MotionLevel = "low"
	MotionMedium MotionLevel = "medium"
	MotionHigh   MotionLevel = "high"
)

func (level *MotionLevel) UnmarshalJSON(raw []byte) error {
	var value string
	*level = MotionMedium
	if string(raw) == "false" {
		*level = MotionOff
	} else if json.Unmarshal(raw, &value) == nil {
		switch MotionLevel(value) {
		case MotionOff, MotionLow, MotionMedium, MotionHigh:
			*level = MotionLevel(value)
		}
	}
	return nil
}

type Settings struct {
	HideChatList       bool        `json:"hide_chat_list"`
	ReadReceipts       bool        `json:"read_receipts"`
	TypingStatus       bool        `json:"typing_status"`
	AutoPhotos         bool        `json:"auto_photos"`
	AutoVoice          bool        `json:"auto_voice"`
	ShowDetails        bool        `json:"show_details"`
	Bell               bool        `json:"bell"`
	ShowHints          bool        `json:"show_hints"`
	CheckUpdates       bool        `json:"check_updates"`
	BackgroundSync     bool        `json:"background_sync"`
	Theme              string      `json:"theme"`
	TickSentColor      string      `json:"tick_sent_color,omitempty"`
	TickDeliveredColor string      `json:"tick_delivered_color,omitempty"`
	TickReadColor      string      `json:"tick_read_color,omitempty"`
	DownloadFolder     string      `json:"download_folder"`
	Avatars            bool        `json:"avatars"`
	Language           string      `json:"language"`
	Notify             bool        `json:"notify"`
	NotifyPreview      bool        `json:"notify_preview"`
	Motion             MotionLevel `json:"motion"`
}

func Default() Settings {
	return Settings{
		ReadReceipts:  true,
		TypingStatus:  true,
		AutoPhotos:    true,
		AutoVoice:     true,
		Avatars:       true,
		Notify:        true,
		NotifyPreview: true,
		Motion:        MotionMedium,
		ShowHints:     true,
		CheckUpdates:  true,
		Theme:         "koyu",
	}
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "whatsapp-tui", "settings.json"), nil
}

func Load() Settings {
	s := Default()
	p, err := Path()
	if err != nil {
		return s
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return s
	}
	if json.Unmarshal(raw, &s) != nil {
		return Default()
	}
	return s
}

func Save(s Settings) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
