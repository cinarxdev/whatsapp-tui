package media

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func Notify(title, body string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	title, body = oneLine(title, 80), oneLine(body, 200)
	switch runtime.GOOS {
	case "windows":
		_, err := powershell(ctx, `
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null
$x = New-Object Windows.Data.Xml.Dom.XmlDocument
$x.LoadXml('<toast><visual><binding template="ToastGeneric"><text></text><text></text></binding></visual><audio silent="true"/></toast>')
$t = $x.GetElementsByTagName('text')
$t.Item(0).AppendChild($x.CreateTextNode('`+psQuote(title)+`')) | Out-Null
$t.Item(1).AppendChild($x.CreateTextNode('`+psQuote(body)+`')) | Out-Null
$app = '{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe'
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($app).Show([Windows.UI.Notifications.ToastNotification]::new($x))`)
		return err
	case "darwin":
		script := `display notification "` + appleQuote(body) + `" with title "` + appleQuote(title) + `"`
		return exec.CommandContext(ctx, "osascript", "-e", script).Run()
	}
	if _, err := exec.LookPath("notify-send"); err != nil {
		return nil
	}
	return exec.CommandContext(ctx, "notify-send", "--app-name=WhatsApp TUI", "--", title, body).Run()
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	return s
}

func psQuote(s string) string { return strings.ReplaceAll(s, "'", "''") }

func appleQuote(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}
