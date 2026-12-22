//go:build !windows

package background

func Supported() bool { return false }

func (t Task) Enable() error { return nil }

func (t Task) Disable() error { return nil }
