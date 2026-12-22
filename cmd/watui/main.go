package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cinarxdev/whatsapp-tui/internal/background"
	"github.com/cinarxdev/whatsapp-tui/internal/console"
	"github.com/cinarxdev/whatsapp-tui/internal/demo"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/tui"
	"github.com/cinarxdev/whatsapp-tui/internal/update"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

var version = "dev"

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}

func main() {
	update.Cleanup()
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("watui", buildVersion())
		return
	}
	conf := settings.Load()
	i18n.Set(conf.Language)
	for i, a := range os.Args {
		if v, ok := strings.CutPrefix(a, "--lang="); ok {
			i18n.Set(v)
		} else if (a == "--lang" || a == "-lang") && i+1 < len(os.Args) {
			i18n.Set(os.Args[i+1])
		}
	}
	var o wacli.Options
	demoMode := flag.Bool("demo", false, i18n.T("main.flag_demo"))
	lang := flag.String("lang", "", i18n.T("main.flag_lang"))
	showVersion := flag.Bool("version", false, i18n.T("main.flag_version"))
	selfUpdate := flag.Bool("update", false, i18n.T("main.flag_update"))
	syncOnce := flag.Bool("sync", false, i18n.T("main.flag_sync"))
	flag.StringVar(&o.Account, "account", "", i18n.T("main.flag_account"))
	flag.StringVar(&o.Store, "store", "", i18n.T("main.flag_store"))
	flag.StringVar(&o.Binary, "wacli", "", i18n.T("main.flag_wacli"))
	flag.Parse()
	if *showVersion {
		fmt.Println("watui", buildVersion())
		return
	}
	if *lang != "" {
		conf.Language = *lang
		i18n.Set(*lang)
	}
	var err error
	if *selfUpdate {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		err = runUpdate(ctx, os.Stdout, buildVersion(), *demoMode, update.Latest, update.Install)
		stop()
	} else if *syncOnce {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		var client *wacli.Client
		if client, err = wacli.NewClient(o); err == nil {
			err = runSync(ctx, os.Stdout, *demoMode, client.SyncOnce)
		}
		stop()
	} else {
		err = run(conf, o, *demoMode)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "watui:", err)
		os.Exit(1)
	}
}

func run(conf settings.Settings, o wacli.Options, demoMode bool) error {
	open := func() (wacli.Backend, error) { return wacli.NewClient(o) }
	if demoMode {
		open = demo.New
	}
	backend, err := open()
	if err != nil {
		return err
	}
	defer backend.Close()

	if err := login(backend); err != nil {
		return err
	}
	model := tui.New(backend, conf)
	model.SetVersion(buildVersion(), demoMode)
	if !demoMode && background.Supported() {
		task := background.Task{Args: backgroundArgs(o)}
		model.SetBackground(func(on bool) error {
			if on {
				return task.Enable()
			}
			return task.Disable()
		})
	}
	defer model.Cleanup()
	out := console.NewOutput(os.Stdout)
	model.SetPictureSink(out.Frame)
	options := append(console.Options(), tea.WithOutput(out), tea.WithAltScreen(), tea.WithMouseAllMotion(), tea.WithReportFocus())
	program := tea.NewProgram(model, options...)
	restore, err := console.Start(program)
	if err != nil {
		return fmt.Errorf(i18n.T("main.not_terminal"), err)
	}
	defer restore()
	_, err = program.Run()
	return err
}

func login(b wacli.Backend) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if st, err := b.CheckStatus(ctx); err != nil || st.Authenticated {
		return err
	}
	fmt.Println(i18n.T("main.login"))
	cmd := b.AuthCmd()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
