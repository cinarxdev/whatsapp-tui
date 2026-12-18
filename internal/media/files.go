package media

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/atotto/clipboard"

	"github.com/cinarxdev/whatsapp-tui/internal/proc"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

var kinds = map[string]string{
	".jpg": "image", ".jpeg": "image", ".png": "image", ".webp": "image",
	".mp4": "video", ".mov": "video", ".3gp": "video", ".m4v": "video",
	".mp3": "audio", ".ogg": "audio", ".oga": "audio", ".opus": "audio", ".m4a": "audio", ".aac": "audio", ".wav": "audio",
}

func Describe(path string) (FileInfo, error) {
	st, err := os.Stat(path)
	if err != nil {
		return FileInfo{}, fmt.Errorf(i18n.T("media.file_missing"), path)
	}
	if st.IsDir() {
		return FileInfo{}, errors.New(i18n.T("media.folder"))
	}
	kind := kinds[strings.ToLower(filepath.Ext(path))]
	if kind == "" {
		kind = "document"
	}
	return FileInfo{Path: path, Name: filepath.Base(path), Size: st.Size(), Kind: kind}, nil
}

func DroppedFiles(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 8000 {
		return nil
	}
	if p := existing(text); p != "" {
		return []string{p}
	}
	var out []string
	for rest := text; rest != ""; rest = strings.TrimSpace(rest) {
		var part string
		if q := rest[0]; q == '"' || q == '\'' {
			end := strings.IndexByte(rest[1:], q)
			if end < 0 {
				return nil
			}
			part, rest = rest[1:end+1], rest[end+2:]
		} else if i := strings.IndexAny(rest, " \r\n\t"); i >= 0 {
			part, rest = rest[:i], rest[i:]
		} else {
			part, rest = rest, ""
		}
		p := existing(part)
		if p == "" {
			return nil
		}
		out = append(out, p)
	}
	return out
}

func existing(s string) string {
	s = strings.Trim(strings.TrimSpace(s), `"'`)
	if !filepath.IsAbs(s) || strings.ContainsAny(s, "\r\n") {
		return ""
	}
	if st, err := os.Stat(s); err != nil || st.IsDir() {
		return ""
	}
	return s
}

func PickFiles(ctx context.Context) ([]string, error) {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.CommandContext(ctx, "osascript", "-e",
			`set fs to choose file with prompt "`+appleQuote(i18n.T("media.pick_title"))+`" with multiple selections allowed`,
			"-e", `set out to ""`, "-e", `repeat with f in fs`, "-e", `set out to out & POSIX path of f & linefeed`, "-e", `end repeat`, "-e", `return out`).Output()
		if exitCode(err) == 1 {
			return nil, nil
		}
		return lines(string(out)), err
	case "linux":
		return unixPicker(ctx)
	}
	out, err := powershell(ctx, `
Add-Type -AssemblyName System.Windows.Forms
$f = New-Object System.Windows.Forms.Form -Property @{TopMost=$true;ShowInTaskbar=$false;Opacity=0;StartPosition='CenterScreen'}
$f.Show(); $f.Activate()
$d = New-Object System.Windows.Forms.OpenFileDialog
$d.Title = '`+psQuote(i18n.T("media.pick_title"))+`'
$d.Multiselect = $true
$d.Filter = '`+psQuote(i18n.T("media.pick_all"))+`|*.*|`+psQuote(i18n.T("media.pick_media"))+`|*.jpg;*.jpeg;*.png;*.webp;*.mp4;*.mov'
if ($d.ShowDialog($f) -eq 'OK') { $d.FileNames }
$f.Close()`)
	return lines(out), err
}

func ClipboardFiles(ctx context.Context) ([]string, error) {
	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("whatsapp-tui-pano-%d.png", time.Now().UnixMilli()))
	if runtime.GOOS != "windows" {
		return unixClipboard(ctx, tmp)
	}
	out, err := powershell(ctx, `
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$c = [System.Windows.Forms.Clipboard]
if ($c::ContainsFileDropList()) { $c::GetFileDropList() | Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } }
elseif ($c::ContainsImage()) { $c::GetImage().Save('`+strings.ReplaceAll(tmp, "'", "''")+`', [System.Drawing.Imaging.ImageFormat]::Png); '`+strings.ReplaceAll(tmp, "'", "''")+`' }`)
	return lines(out), err
}

func powershell(ctx context.Context, script string) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New(i18n.T("media.windows_only"))
	}
	script = "[Console]::OutputEncoding=[System.Text.Encoding]::UTF8\n$ProgressPreference='SilentlyContinue'\n" + script
	u := utf16.Encode([]rune(script))
	raw := make([]byte, len(u)*2)
	for i, c := range u {
		raw[i*2], raw[i*2+1] = byte(c), byte(c>>8)
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(raw))
	proc.Hide(cmd)
	out, err := cmd.Output()
	return string(out), err
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func CopyText(s string) error { return clipboard.WriteAll(s) }

var risky = map[string]bool{
	".exe": true, ".msi": true, ".bat": true, ".cmd": true, ".ps1": true, ".vbs": true, ".vbe": true, ".js": true, ".jse": true,
	".wsf": true, ".scr": true, ".com": true, ".pif": true, ".lnk": true, ".hta": true, ".reg": true, ".jar": true, ".apk": true,
	".url": true, ".iso": true, ".img": true, ".cpl": true, ".msc": true, ".appx": true, ".msix": true, ".py": true, ".html": true, ".htm": true, ".svg": true,
}

func OpenExternal(path string) (revealed bool, err error) {
	if _, err := os.Stat(path); err != nil {
		return false, errors.New(i18n.T("media.no_file"))
	}
	if risky[strings.ToLower(filepath.Ext(path))] || filepath.Ext(path) == "" {
		return true, Reveal(path)
	}
	return false, launch(path)
}

func Reveal(path string) error {
	if runtime.GOOS != "windows" {
		return launch(filepath.Dir(path))
	}
	return exec.Command("explorer.exe", "/select,", filepath.Clean(path)).Start()
}

func OpenURL(link string) error {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New(i18n.T("media.bad_link"))
	}
	return launch(u.String())
}

func launch(target string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", target).Start()
	case "darwin":
		return exec.Command("open", target).Start()
	}
	return exec.Command("xdg-open", target).Start()
}

func HumanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return strings.Replace(fmt.Sprintf("%.1f GB", float64(n)/(1<<30)), ".", ",", 1)
	case n >= 1<<20:
		return strings.Replace(fmt.Sprintf("%.1f MB", float64(n)/(1<<20)), ".", ",", 1)
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func exitCode(err error) int {
	var e *exec.ExitError
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	return 0
}

func unixPicker(ctx context.Context) ([]string, error) {
	title := i18n.T("media.pick_title")
	if _, err := exec.LookPath("zenity"); err == nil {
		out, err := exec.CommandContext(ctx, "zenity", "--file-selection", "--multiple", "--separator=\n", "--title="+title).Output()
		if exitCode(err) == 1 {
			return nil, nil
		}
		return lines(string(out)), err
	}
	if _, err := exec.LookPath("kdialog"); err == nil {
		out, err := exec.CommandContext(ctx, "kdialog", "--getopenfilename", ".", "--multiple", "--separate-output", "--title", title).Output()
		if exitCode(err) == 1 {
			return nil, nil
		}
		return lines(string(out)), err
	}
	return nil, errors.New(i18n.T("media.no_picker"))
}

func unixClipboard(ctx context.Context, tmp string) ([]string, error) {
	var cmd *exec.Cmd
	switch {
	case runtime.GOOS == "darwin":
		if _, err := exec.LookPath("pngpaste"); err != nil {
			return nil, errors.New(i18n.T("media.no_clipboard_tool"))
		}
		cmd = exec.CommandContext(ctx, "pngpaste", tmp)
		if cmd.Run() != nil {
			return nil, nil
		}
		return []string{tmp}, nil
	case os.Getenv("WAYLAND_DISPLAY") != "":
		cmd = exec.CommandContext(ctx, "wl-paste", "--no-newline", "--type", "image/png")
	default:
		cmd = exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-t", "image/png", "-o")
	}
	if _, err := exec.LookPath(cmd.Path); err != nil && !filepath.IsAbs(cmd.Path) {
		return nil, errors.New(i18n.T("media.no_clipboard_tool"))
	}
	png, err := cmd.Output()
	if err != nil || len(png) < 8 || string(png[1:4]) != "PNG" {
		return nil, nil
	}
	if err := os.WriteFile(tmp, png, 0o600); err != nil {
		return nil, err
	}
	return []string{tmp}, nil
}
