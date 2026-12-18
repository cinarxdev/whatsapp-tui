package update

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func fakeProgram(t *testing.T) []byte {
	if runtime.GOOS != "windows" {
		return []byte("#!/bin/sh\n[ \"$1\" = --version ] && echo 'watui v1.2.0'\n")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "fake.go")
	dst := filepath.Join(dir, "fake.exe")
	must(t, os.WriteFile(src, []byte(`package main
import "os"
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		os.Stdout.WriteString("watui v1.2.0\n")
	}
}`), 0o600))
	cmd := exec.Command("go", "build", "-o", dst, src)
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build helper: %v %s", err, out)
	}
	data, err := os.ReadFile(dst)
	must(t, err)
	return data
}

func serve(t *testing.T, data []byte, mode string) source {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.UserAgent() != "watui/v1.1.0" || r.Header.Get("Accept") != "application/vnd.github+json" {
			t.Error(r.Method, r.Header)
		}
		base := "/download/v1.2.0/"
		switch r.URL.Path {
		case "/latest":
			var assets []map[string]string
			for _, name := range []string{"checksums.txt", archiveName(), "other.zip"} {
				if mode == "missing" && name == archiveName() {
					continue
				}
				url := "http://" + r.Host + base + name
				if mode == "foreign" && name == "checksums.txt" {
					url = "https://other.invalid/checksums.txt"
				}
				assets = append(assets, map[string]string{"name": name, "browser_download_url": url})
			}
			json.NewEncoder(w).Encode(map[string]any{"tag_name": "v1.2.0", "assets": assets})
		case base + "checksums.txt":
			sum := sha256.Sum256(data)
			if mode == "mismatch" {
				sum[0] ^= 1
			}
			fmt.Fprintf(w, "%x  other.zip\n%x  %s\n", sha256.Sum256(data), sum, archiveName())
		case base + archiveName():
			if mode == "oversized" {
				w.Header().Set("Content-Length", fmt.Sprint(maxSize+1))
				return
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			w.Write(data)
		default:
			t.Error(r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return source{server.URL + "/latest", server.URL + "/download/"}
}

func TestInstall(t *testing.T) {
	windows := runtime.GOOS == "windows"
	name := "watui"
	if windows {
		name += ".exe"
	}
	program := fakeProgram(t)
	archive := makeArchive(t, windows, name, program)
	ctx := WithVersion(t.Context(), "v1.1.0")
	for mode, want := range map[string]error{
		"success": nil, "mismatch": ErrChecksum, "corrupt": ErrArchive, "missing": ErrAsset,
		"foreign": ErrAsset, "invalid": ErrBinary, "oversized": ErrSize,
		"replaced": ErrChanged,
	} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			exe := filepath.Join(dir, name)
			must(t, os.WriteFile(exe, []byte("original"), 0o755))
			data := archive
			switch mode {
			case "corrupt":
				data = []byte("broken")
			case "invalid":
				data = makeArchive(t, windows, name, []byte("invalid executable"))
			}
			s := serve(t, data, mode)
			rel, err := s.latest(ctx)
			var done, total int64
			original := "original"
			if err == nil {
				err = s.install(ctx, exe, rel, func(d, n int64) {
					done, total = d, n
					if mode == "replaced" && d == n {
						original = "another installation"
						must(t, os.WriteFile(exe+".other", []byte(original), 0o755))
						must(t, os.Rename(exe+".other", exe))
					}
				})
			}
			if !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
			got, err := os.ReadFile(exe)
			must(t, err)
			if want == nil {
				if done != int64(len(data)) || total != done || !bytes.Equal(program, got) {
					t.Fatal("incomplete install", done, total)
				}
				must(t, verify(ctx, exe, rel.Tag))
				if verify(ctx, exe, "v1.3.0") != ErrBinary {
					t.Fatal("wrong version accepted")
				}
				if windows {
					old, err := os.ReadFile(exe + ".old")
					must(t, err)
					if string(old) != "original" {
						t.Fatal("lost backup")
					}
					must(t, removeOld(exe))
				} else if info, err := os.Stat(exe); err != nil || info.Mode().Perm() != 0o755 {
					t.Fatal(info, err)
				}
			} else if string(got) != original {
				t.Fatal("original changed")
			}
			files, err := os.ReadDir(dir)
			must(t, err)
			if len(files) != 1 {
				t.Fatal("leftovers", files)
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	s := source{downloads: "https://example.invalid/"}
	base := s.downloads + "v1.2.0/"
	rel := Release{"v1.2.0", base + archiveName(), base + "checksums.txt"}
	missing := filepath.Join(t.TempDir(), "missing", "watui")
	for _, tc := range []struct {
		version, path string
		want          error
	}{
		{"v1.1.0", `C:\Users\me\ScOoP\APPS\watui\current\watui.exe`, ErrScoop},
		{"dev", missing, ErrVersion},
		{"v1.0.0-rc", missing, ErrVersion},
		{"v0.0.0-20261217010203-123456abcdef", missing, ErrGoInstall},
		{"v1.1.0", missing, ErrDirectory},
		{"v1.2.0", missing, ErrNotNewer},
		{"v1.3.0", missing, ErrNotNewer},
	} {
		if err := s.install(WithVersion(t.Context(), tc.version), tc.path, rel, nil); err != tc.want {
			t.Errorf("%s: got %v, want %v", tc.version, err, tc.want)
		}
	}
}

func TestWindowsRollbackAndCleanup(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "watui.exe")
	must(t, os.WriteFile(exe, []byte("original"), 0o755))
	must(t, os.WriteFile(exe+".old", []byte("stale"), 0o755))
	next := exe + ".new"
	must(t, os.WriteFile(next, []byte("replacement"), 0o755))
	fail := errors.New("second rename failed")
	calls := 0
	err := swapWindows(exe, next, func(from, to string) error {
		calls++
		if calls == 2 {
			return fail
		}
		return os.Rename(from, to)
	})
	if err != fail || calls != 3 {
		t.Fatal(calls, err)
	}
	data, err := os.ReadFile(exe)
	must(t, err)
	if string(data) != "original" {
		t.Fatal("rollback failed")
	}
	must(t, swapWindows(exe, next, os.Rename))
	must(t, removeOld(exe))
	must(t, removeOld(exe))
	if _, err := os.Stat(exe + ".old"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
