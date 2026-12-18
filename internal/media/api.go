package media

import "time"

type Frame struct {
	Text  string
	Cols  int
	Rows  int
	Sixel string
}

type AudioInfo struct {
	Duration time.Duration
	Wave     []float64
}

type PlayerState struct {
	Path     string
	Playing  bool
	Finished bool
	Position time.Duration
	Duration time.Duration
	Speed    float64
}

type FileInfo struct {
	Path string
	Name string
	Size int64
	Kind string
}
