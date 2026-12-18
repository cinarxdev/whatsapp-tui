package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func makeArchive(t *testing.T, windows bool, name string, binary []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	entries := []struct {
		name string
		data []byte
	}{{"LICENSE", []byte("license")}, {name, binary}, {"README.md", []byte("readme")}}
	if windows {
		z := zip.NewWriter(&buf)
		for _, e := range entries {
			w, err := z.Create(e.name)
			must(t, err)
			_, err = w.Write(e.data)
			must(t, err)
		}
		must(t, z.Close())
	} else {
		gz := gzip.NewWriter(&buf)
		w := tar.NewWriter(gz)
		for _, e := range entries {
			must(t, w.WriteHeader(&tar.Header{Name: e.name, Size: int64(len(e.data)), Mode: 0o755}))
			_, err := w.Write(e.data)
			must(t, err)
		}
		must(t, w.Close())
		must(t, gz.Close())
	}
	return buf.Bytes()
}

func TestExtract(t *testing.T) {
	for _, name := range []string{"watui", "watui.exe"} {
		windows := strings.HasSuffix(name, ".exe")
		for _, entry := range []string{name, "../" + name, "/" + name, "dir\\" + name, "unrelated"} {
			data := makeArchive(t, windows, entry, []byte("program"))
			src := bytes.NewReader(data)
			var dst bytes.Buffer
			var err error
			if windows {
				err = extractZip(src, int64(len(data)), &dst)
			} else {
				err = extractTar(src, &dst)
			}
			if entry == name {
				must(t, err)
				if dst.String() != "program" {
					t.Fatal(dst.String())
				}
			} else if err != ErrArchive || dst.Len() != 0 {
				t.Fatal(entry, err)
			}
		}
	}
}
