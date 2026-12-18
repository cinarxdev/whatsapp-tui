package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type UpdateCheck struct {
	Checked  time.Time `json:"checked"`
	Tag      string    `json:"tag"`
	Failed   bool      `json:"failed,omitempty"`
	Notified string    `json:"notified,omitempty"`
}

func LastUpdateCheck() UpdateCheck {
	path, err := Path()
	if err != nil {
		return UpdateCheck{}
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "update.json"))
	var check UpdateCheck
	if err != nil || json.Unmarshal(data, &check) != nil {
		return UpdateCheck{}
	}
	return check
}

func (check UpdateCheck) Save() error {
	path, err := Path()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".update-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(check)
	if closeErr := tmp.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "update.json"))
}
