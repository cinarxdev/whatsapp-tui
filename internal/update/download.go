package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strings"
	"time"
)

const maxSize = 100 << 20

type counter struct {
	done, total int64
	progress    func(int64, int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.done += int64(len(p))
	if c.progress != nil && c.done <= maxSize {
		c.progress(c.done, c.total)
	}
	return len(p), nil
}

func download(ctx context.Context, rel Release, file *os.File, progress func(int64, int64)) error {
	resp, err := get(ctx, rel.ArchiveURL, 3*time.Minute)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxSize {
		return ErrSize
	}
	hash := sha256.New()
	count := &counter{total: resp.ContentLength, progress: progress}
	n, err := io.Copy(io.MultiWriter(file, hash, count), io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return err
	}
	if n > maxSize {
		return ErrSize
	}
	data, err := readSmall(ctx, rel.ChecksumsURL)
	if err != nil {
		return err
	}
	want := hex.EncodeToString(hash.Sum(nil))
	found := false
	for line := range strings.SplitSeq(string(data), "\n") {
		sum, name, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "  ")
		if ok && name == archiveName() {
			if found || !strings.EqualFold(sum, want) {
				return ErrChecksum
			}
			found = true
		}
	}
	if !found {
		return ErrChecksum
	}
	return nil
}
