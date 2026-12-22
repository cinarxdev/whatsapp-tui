package background

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const Minutes = 15

type Task struct {
	Args []string
}

func (t Task) name() string {
	if len(t.Args) == 0 {
		return "watui background sync"
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.Join(t.Args, "\x00")))
	return fmt.Sprintf("watui background sync %08x", h.Sum32())
}

var scoop = regexp.MustCompile(`(?i)([\\/]scoop[\\/]apps[\\/]watui[\\/])[^\\/]+`)

func program() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return "", err
	}
	return scoop.ReplaceAllString(path, "${1}current"), nil
}
