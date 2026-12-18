package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"runtime"
)

func extract(src, dst *os.File) error {
	size, err := src.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return extractZip(src, size, dst)
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return extractTar(src, dst)
}

func copyBinary(dst io.Writer, src io.Reader) error {
	n, err := io.Copy(dst, io.LimitReader(src, maxSize+1))
	if err != nil || n == 0 {
		return ErrArchive
	}
	if n > maxSize {
		return ErrSize
	}
	return nil
}

func extractZip(src io.ReaderAt, size int64, dst io.Writer) error {
	z, err := zip.NewReader(src, size)
	if err != nil {
		return ErrArchive
	}
	var binary *zip.File
	for _, file := range z.File {
		if !file.Mode().IsRegular() {
			return ErrArchive
		}
		switch file.Name {
		case "README.md", "LICENSE":
			continue
		case "watui.exe":
			if binary != nil {
				return ErrArchive
			}
			binary = file
		default:
			return ErrArchive
		}
	}
	if binary == nil {
		return ErrArchive
	}
	r, err := binary.Open()
	if err != nil {
		return ErrArchive
	}
	defer r.Close()
	return copyBinary(dst, r)
}

func extractTar(src io.Reader, dst io.Writer) error {
	gz, err := gzip.NewReader(src)
	if err != nil {
		return ErrArchive
	}
	defer gz.Close()
	limited := &io.LimitedReader{R: gz, N: maxSize + 1<<20}
	tr := tar.NewReader(limited)
	found := false
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil || h.Typeflag != tar.TypeReg {
			return ErrArchive
		}
		switch h.Name {
		case "README.md", "LICENSE":
			continue
		case "watui":
			if found {
				return ErrArchive
			}
			if err := copyBinary(dst, tr); err != nil {
				return err
			}
			found = true
		default:
			return ErrArchive
		}
	}
	if _, err := io.Copy(io.Discard, limited); err != nil || limited.N == 0 || !found {
		return ErrArchive
	}
	return nil
}
