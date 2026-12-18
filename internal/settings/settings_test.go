package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckUpdates(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"APPDATA", "HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(key, dir)
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"avatars":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Load()
	if !s.CheckUpdates || s.Avatars {
		t.Fatal(s)
	}
	s.CheckUpdates = false
	if err := Save(s); err != nil || Load().CheckUpdates {
		t.Fatal("check_updates did not stay off", err)
	}
}

func TestMotionJSON(t *testing.T) {
	for raw, want := range map[string]MotionLevel{
		"true": MotionMedium, "false": MotionOff,
		`"off"`: MotionOff, `"low"`: MotionLow, `"medium"`: MotionMedium, `"high"`: MotionHigh,
		`"unknown"`: MotionMedium, "null": MotionMedium, "1": MotionMedium,
	} {
		s := Default()
		if err := json.Unmarshal([]byte(`{"motion":`+raw+`,"avatars":false}`), &s); err != nil || s.Motion != want || s.Avatars {
			t.Errorf("motion %s: %v, %v", raw, s, err)
		}
		out, err := json.Marshal(s)
		var saved map[string]json.RawMessage
		if err != nil || json.Unmarshal(out, &saved) != nil || string(saved["motion"]) != `"`+string(want)+`"` {
			t.Errorf("motion %s saved as %s", raw, out)
		}
	}
}

func TestChatListPreference(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"APPDATA", "HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(key, dir)
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if Load().HideChatList {
		t.Fatal("hidden by default")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"theme":"nord"}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := Load()
	if s.HideChatList || s.Theme != "nord" {
		t.Fatal("legacy preference", s)
	}
	s.HideChatList = true
	if err := Save(s); err != nil || Load() != s {
		t.Fatal("did not persist", err)
	}
}
