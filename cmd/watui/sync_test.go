package main

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func TestRunSync(t *testing.T) {
	var out bytes.Buffer
	once := func(n int, err error) func(context.Context) (int, error) {
		return func(context.Context) (int, error) { return n, err }
	}
	if err := runSync(context.Background(), &out, false, once(7, nil)); err != nil || !bytes.Contains(out.Bytes(), []byte("7")) {
		t.Fatal(err, out.String())
	}
	if err := runSync(context.Background(), &out, false, once(0, wacli.ErrBusy)); err != nil {
		t.Fatal("an open watui is not an error", err)
	}
	if err := runSync(context.Background(), &out, false, once(0, errors.New("x"))); err == nil {
		t.Fatal("error lost")
	}
	if err := runSync(context.Background(), &out, true, func(context.Context) (int, error) { t.Fatal("demo must not sync"); return 0, nil }); err == nil {
		t.Fatal("demo")
	}
}

func TestBackgroundArgs(t *testing.T) {
	if got := backgroundArgs(wacli.Options{}); got != nil {
		t.Fatal(got)
	}
	path, _ := filepath.Abs("store")
	if got := backgroundArgs(wacli.Options{Account: "work", Store: "store"}); !slices.Equal(got, []string{"--account", "work", "--store", path}) {
		t.Fatal(got)
	}
}
