package background

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestDefinition(t *testing.T) {
	text := definition("S-1-5-21-1", `C:\Windows\System32\conhost.exe`, `C:\Çınar & co\watui.exe`, []string{"--store", `D:\my store`})
	var task struct {
		Interval  string `xml:"Triggers>TimeTrigger>Repetition>Interval"`
		Policy    string `xml:"Settings>MultipleInstancesPolicy"`
		Command   string `xml:"Actions>Exec>Command"`
		Arguments string `xml:"Actions>Exec>Arguments"`
	}
	if err := xml.Unmarshal([]byte(strings.Replace(text, "UTF-16", "UTF-8", 1)), &task); err != nil {
		t.Fatal(err)
	}
	if task.Interval != "PT15M" || task.Policy != "IgnoreNew" || task.Command != `C:\Windows\System32\conhost.exe` ||
		task.Arguments != `--headless "C:\Çınar & co\watui.exe" --sync --store "D:\my store"` {
		t.Fatalf("%+v", task)
	}
}

func TestNames(t *testing.T) {
	a, b := Task{}.name(), Task{Args: []string{"--account", "work"}}.name()
	if a == b || a != "watui background sync" {
		t.Fatal(a, b)
	}
	if got := scoop.ReplaceAllString(`C:\Users\x\scoop\apps\watui\1.4.0\watui.exe`, "${1}current"); got != `C:\Users\x\scoop\apps\watui\current\watui.exe` {
		t.Fatal(got)
	}
}
