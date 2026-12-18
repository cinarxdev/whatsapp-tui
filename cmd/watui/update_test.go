package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/update"
)

func TestRunUpdate(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	for _, tc := range []struct {
		lang, tag  string
		demo, fail bool
		want       string
	}{
		{"en", "v1.1.0", false, false, "watui v1.1.0 is up to date"},
		{"en", "v1.0.0", false, false, "watui v1.1.0 is up to date"},
		{"en", "v1.2.0", false, false, "Updated to v1.2.0. Your login and messages are unchanged."},
		{"tr", "v1.2.0", false, false, "Oturumun ve mesajların aynı kaldı."},
		{"en", "v1.2.0", true, false, "Disabled in demo"},
		{"tr", "v1.2.0", false, true, "SHA-256"},
	} {
		i18n.Set(tc.lang)
		var out bytes.Buffer
		checked, installed := false, false
		err := runUpdate(t.Context(), &out, "v1.1.0", tc.demo, func(context.Context) (update.Release, error) {
			checked = true
			return update.FromTag(tc.tag), nil
		}, func(ctx context.Context, rel update.Release, progress func(int64, int64)) error {
			installed = true
			progress(1, 2)
			progress(2, 2)
			if tc.fail {
				return update.ErrChecksum
			}
			return nil
		})
		if checked == tc.demo || installed != (!tc.demo && tc.tag == "v1.2.0") || (err != nil) != (tc.fail || tc.demo) {
			t.Fatal(tc, checked, installed, err)
		}
		result := out.String()
		if err != nil {
			result = err.Error()
		}
		if !strings.Contains(result, tc.want) || installed && !strings.Contains(out.String(), "50") || tc.fail && !errors.Is(err, update.ErrChecksum) {
			t.Fatal(tc, out.String(), err)
		}
	}
}
