package subsonic

import "strings"

// Song is the complete browser-facing allowlist. Never forward paths, URLs,
// artwork, user ratings or the full upstream object.
type Song struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Duration int    `json:"duration"`
	Suffix   string `json:"suffix"`
	Marker   string `json:"marker,omitempty"`
}

type track struct {
	Song
	Directory bool `json:"isDir"`
	Video     bool `json:"isVideo"`
}

// Prefer the A/B/C samples from tesla-pilot. A random batch need not contain
// every format; fill unused slots without claiming those samples meet P02.
func selectSongs(batch []track) []Song {
	out := make([]Song, 0, 3)
	used := make(map[string]bool)
	pick := func(suffix string, minSeconds int) {
		for _, t := range batch {
			if used[t.ID] || t.Directory || t.Video || t.Duration < minSeconds ||
				strings.TrimSpace(t.ID) == "" || strings.TrimSpace(t.Title) == "" {
				continue
			}
			t.Suffix = strings.ToLower(t.Suffix)
			if suffix != "" && t.Suffix != suffix {
				continue
			}
			used[t.ID] = true
			out = append(out, t.Song)
			return
		}
	}
	pick("flac", 180)
	pick("flac", 1)
	pick("ogg", 1)
	for i := len(out); i < 3; i++ {
		pick("", 1)
	}
	return out
}
