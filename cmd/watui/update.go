package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/update"
)

func runUpdate(ctx context.Context, out io.Writer, version string, demo bool,
	latest func(context.Context) (update.Release, error),
	install func(context.Context, update.Release, func(int64, int64)) error) error {
	fmt.Fprintln(out, i18n.T("update.current", version))
	if demo {
		return errors.New(i18n.T("update.demo"))
	}
	if err := update.CheckVersion(version); err != nil {
		return err
	}
	ctx = update.WithVersion(ctx, version)
	rel, err := latest(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, i18n.T("update.latest", rel.Tag))
	if !update.Newer(rel.Tag, version) {
		fmt.Fprintln(out, i18n.T("update.upToDate", version))
		return nil
	}
	last := ""
	err = install(ctx, rel, func(done, total int64) {
		line := i18n.T("update.bytes", done/1024)
		if total > 0 {
			line = i18n.T("update.progress", done*100/total)
		}
		if line != last {
			fmt.Fprint(out, "\r", line)
			last = line
		}
	})
	if last != "" {
		fmt.Fprintln(out)
	}
	if err != nil {
		return fmt.Errorf(i18n.T("update.failed"), err)
	}
	fmt.Fprintln(out, i18n.T("update.success", rel.Tag))
	return nil
}
