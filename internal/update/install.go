package update

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/proc"
)

func executable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func Cleanup() {
	if exe, err := executable(); err == nil {
		_ = removeOld(exe)
	}
}

func removeOld(exe string) error {
	path := exe + ".old"
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrDirectory
	}
	return os.Remove(path)
}

func Install(ctx context.Context, rel Release, progress func(done, total int64)) error {
	exe, err := executable()
	if err != nil {
		return err
	}
	return github.install(ctx, exe, rel, progress)
}

func (s source) install(ctx context.Context, exe string, rel Release, progress func(int64, int64)) error {
	if strings.Contains(strings.ReplaceAll(strings.ToLower(exe), "\\", "/"), "/scoop/apps/") {
		return ErrScoop
	}
	if err := CheckVersion(current(ctx)); err != nil {
		return err
	}
	if err := s.validate(rel); err != nil {
		return err
	}
	if !Newer(rel.Tag, current(ctx)) {
		return ErrNotNewer
	}

	dir := filepath.Dir(exe)
	archive, err := os.CreateTemp(dir, ".watui-archive-*")
	if err != nil {
		return ErrDirectory
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	running, err := os.Open(exe)
	if err != nil {
		return ErrChanged
	}
	original, err := running.Stat()
	running.Close()
	if err != nil || !original.Mode().IsRegular() {
		return ErrChanged
	}
	if err := download(ctx, rel, archive, progress); err != nil {
		return err
	}
	pattern := ".watui-new-*"
	if runtime.GOOS == "windows" {
		pattern += ".exe"
	}
	next, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return ErrDirectory
	}
	defer os.Remove(next.Name())
	defer next.Close()
	if err := extract(archive, next); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		if err := next.Chmod(0o755); err != nil {
			return err
		}
	}
	if err := next.Close(); err != nil {
		return err
	}
	if err := verify(ctx, next.Name(), rel.Tag); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if info, err := os.Lstat(exe); err != nil || !info.Mode().IsRegular() || !os.SameFile(original, info) {
		return ErrChanged
	}
	if runtime.GOOS == "windows" {
		return swapWindows(exe, next.Name(), os.Rename)
	}
	return os.Rename(next.Name(), exe)
}

func verify(ctx context.Context, path, tag string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	proc.Hide(cmd)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	line := strings.TrimSuffix(strings.TrimSuffix(string(out), "\n"), "\r")
	if err != nil || line != "watui "+tag {
		return ErrBinary
	}
	return nil
}

func swapWindows(exe, next string, rename func(string, string) error) error {
	if err := removeOld(exe); err != nil {
		return err
	}
	old := exe + ".old"
	if err := rename(exe, old); err != nil {
		return err
	}
	if err := rename(next, exe); err != nil {
		if restore := rename(old, exe); restore != nil {
			if link := os.Link(old, exe); link != nil {
				return errors.Join(err, restore, link)
			}
		}
		return err
	}
	return nil
}
