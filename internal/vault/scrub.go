package vault

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
)

// minScrubLen: nilai lebih pendek dari ini tidak di-scrub (akan merusak output).
const minScrubLen = 4

type scrubItem struct{ pattern, label string }

// Scrubber mengganti nilai secret (dan varian encoding umumnya) di teks menjadi «vault:NAME».
type Scrubber struct{ items []scrubItem }

// NewScrubber membangun redactor dari pasangan label->nilai.
func NewScrubber(secrets map[string]string) *Scrubber {
	seen := map[string]bool{}
	s := &Scrubber{}
	for label, v := range secrets {
		if len(v) < minScrubLen {
			continue
		}
		for _, p := range variants(v) {
			if len(p) < minScrubLen || seen[p] {
				continue
			}
			seen[p] = true
			s.items = append(s.items, scrubItem{p, label})
		}
	}
	// terpanjang dulu agar varian yang memuat varian lain tertangkap utuh
	sort.SliceStable(s.items, func(i, j int) bool { return len(s.items[i].pattern) > len(s.items[j].pattern) })
	return s
}

func variants(v string) []string {
	b := []byte(v)
	out := []string{
		v,
		base64.StdEncoding.EncodeToString(b),
		base64.RawStdEncoding.EncodeToString(b),
		base64.URLEncoding.EncodeToString(b),
		base64.RawURLEncoding.EncodeToString(b),
		url.QueryEscape(v),
		url.PathEscape(v),
		strings.ReplaceAll(v, "'", `'\''`), // shell single-quote
	}
	if j, err := json.Marshal(v); err == nil && len(j) > 2 {
		out = append(out, string(j[1:len(j)-1]))
	}
	// nilai multibaris: tiap barisnya juga dianggap rahasia
	if strings.ContainsAny(v, "\r\n") {
		for _, ln := range strings.FieldsFunc(v, func(r rune) bool { return r == '\n' || r == '\r' }) {
			out = append(out, strings.TrimSpace(ln))
		}
	}
	return out
}

// Scrub mengembalikan teks tanpa nilai secret.
func (s *Scrubber) Scrub(text string) string {
	for _, it := range s.items {
		if strings.Contains(text, it.pattern) {
			text = strings.ReplaceAll(text, it.pattern, "«vault:"+it.label+"»")
		}
	}
	return text
}
