package models

import (
	"strings"
	"time"
)

// Design is a self-contained interactive HTML file, such as a 3D model.
// The site calls these "models"; the Go name avoids clashing with this package.
type Design struct {
	ID        int
	Title     string
	Slug      string
	Summary   string
	Notes     string // Markdown
	Details   string // one fact per line
	File      string // file name inside the designs directory
	Cover     string // public image path
	Spin      string // public image path: 24 frames, 6 across by 4 down
	Status    string // "draft", "published"
	Featured  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (d *Design) DetailList() []string { return Lines(d.Details) }

// Lines splits text into trimmed, non-empty lines.
func Lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
