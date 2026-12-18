package update

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

type Error string

func (e Error) Error() string { return i18n.T(string(e)) }

const (
	ErrVersion   Error = "update.version"
	ErrGoInstall Error = "update.go"
	ErrScoop     Error = "update.scoop"
	ErrDirectory Error = "update.directory"
	ErrAsset     Error = "update.asset"
	ErrChecksum  Error = "update.checksum"
	ErrArchive   Error = "update.archive"
	ErrSize      Error = "update.size"
	ErrBinary    Error = "update.binary"
	ErrChanged   Error = "update.changed"
	ErrTag       Error = "update.tag"
	ErrNotNewer  Error = "update.notNewer"
)

type versionKey struct{}

func WithVersion(ctx context.Context, version string) context.Context {
	return context.WithValue(ctx, versionKey{}, version)
}

func current(ctx context.Context) string {
	v, _ := ctx.Value(versionKey{}).(string)
	if v == "" {
		return "dev"
	}
	return v
}

func parse(tag string) ([3]uint64, bool) {
	var v [3]uint64
	if !strings.HasPrefix(tag, "v") {
		return v, false
	}
	parts := strings.SplitN(tag[1:], ".", 4)
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil || len(p) > 1 && p[0] == '0' {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

var pseudo = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+-.*[0-9]{14}-[a-f0-9]+(\+incompatible)?$`)

func CheckVersion(version string) error {
	if pseudo.MatchString(version) {
		return ErrGoInstall
	}
	if _, ok := parse(version); !ok {
		return ErrVersion
	}
	return nil
}

func Newer(latest, installed string) bool {
	a, validA := parse(latest)
	b, validB := parse(installed)
	if !validA || !validB {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
