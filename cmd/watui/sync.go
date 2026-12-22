package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func runSync(ctx context.Context, out io.Writer, demo bool, once func(context.Context) (int, error)) error {
	if demo {
		return errors.New(i18n.T("background.demo"))
	}
	n, err := once(ctx)
	if errors.Is(err, wacli.ErrBusy) {
		fmt.Fprintln(out, i18n.T("background.busy"))
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(out, i18n.T("background.stored", n))
	return nil
}

func backgroundArgs(o wacli.Options) []string {
	var args []string
	for _, a := range [][2]string{{"--account", o.Account}, {"--store", o.Store}, {"--wacli", o.Binary}} {
		if a[1] == "" {
			continue
		}
		if a[0] != "--account" {
			if path, err := filepath.Abs(a[1]); err == nil {
				a[1] = path
			}
		}
		args = append(args, a[0], a[1])
	}
	return args
}
