package background

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"

	"github.com/cinarxdev/whatsapp-tui/internal/proc"
)

func Supported() bool { return true }

func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func definition(userID, host, exe string, args []string) string {
	line := make([]string, 0, len(args)+3)
	for _, a := range append([]string{"--headless", exe, "--sync"}, args...) {
		line = append(line, windows.EscapeArg(a))
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>Keeps watui messages up to date while watui is closed.</Description></RegistrationInfo>
  <Triggers>
    <TimeTrigger>
      <Repetition><Interval>PT` + strconv.Itoa(Minutes) + `M</Interval></Repetition>
      <StartBoundary>2026-01-01T00:00:00</StartBoundary>
    </TimeTrigger>
  </Triggers>
  <Principals><Principal id="Author"><UserId>` + escape(userID) + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>LeastPrivilege</RunLevel></Principal></Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>true</RunOnlyIfNetworkAvailable>
    <ExecutionTimeLimit>PT6H</ExecutionTimeLimit>
    <Priority>7</Priority>
  </Settings>
  <Actions Context="Author"><Exec><Command>` + escape(host) + `</Command><Arguments>` + escape(strings.Join(line, " ")) + `</Arguments></Exec></Actions>
</Task>`
}

func schtasks(args ...string) error {
	cmd := exec.Command("schtasks.exe", args...)
	proc.Hide(cmd)
	out, err := cmd.CombinedOutput()
	if text := strings.TrimSpace(string(out)); err != nil && text != "" {
		return errors.New(text)
	}
	return err
}

func (t Task) Enable() error {
	exe, err := program()
	if err != nil {
		return err
	}
	u, err := user.Current()
	if err != nil {
		return err
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "watui-task-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = binary.Write(f, binary.LittleEndian, append([]uint16{0xFEFF}, utf16.Encode([]rune(definition(u.Uid, filepath.Join(system, "conhost.exe"), exe, t.Args)))...))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return schtasks("/Create", "/F", "/TN", t.name(), "/XML", f.Name())
}

func (t Task) Disable() error {
	if schtasks("/Query", "/TN", t.name()) != nil {
		return nil
	}
	return schtasks("/Delete", "/F", "/TN", t.name())
}
