// Package dict holds the embedded word-frequency lists. Each list is a sorted
// text blob ("word<TAB>zipf\n" per line) that is searched in place, so nothing
// is parsed into maps and the lists cost almost no heap.
package dict

import (
	"bytes"
	_ "embed"
	"sort"

	"easyswitcher/internal/layout"
)

//go:embed data/en.txt
var enData []byte

//go:embed data/ru.txt
var ruData []byte

//go:embed data/uk.txt
var ukData []byte

type list struct {
	data []byte
	off  []uint32 // start of every line, plus len(data) as the final entry
}

func newList(data []byte) list {
	n := bytes.Count(data, []byte{'\n'})
	off := make([]uint32, 0, n+1)
	start := 0
	for i, c := range data {
		if c == '\n' {
			off = append(off, uint32(start))
			start = i + 1
		}
	}
	off = append(off, uint32(len(data)))
	return list{data: data, off: off}
}

// get binary-searches the list for word (already lower-case).
func (l list) get(word string) (float64, bool) {
	n := len(l.off) - 1
	i := sort.Search(n, func(i int) bool {
		line := l.data[l.off[i]:l.off[i+1]]
		t := bytes.IndexByte(line, '\t')
		return string(line[:t]) >= word
	})
	if i >= n {
		return 0, false
	}
	line := l.data[l.off[i]:l.off[i+1]]
	t := bytes.IndexByte(line, '\t')
	if string(line[:t]) != word {
		return 0, false
	}
	return parseZipf(line[t+1:]), true
}

// parseZipf parses "d.d" without allocating.
func parseZipf(b []byte) float64 {
	var v, frac float64
	div := 1.0
	seenDot := false
	for _, c := range b {
		switch {
		case c == '.':
			seenDot = true
		case c >= '0' && c <= '9':
			if seenDot {
				div *= 10
				frac += float64(c-'0') / div
			} else {
				v = v*10 + float64(c-'0')
			}
		}
	}
	return v + frac
}

// Dicts is the set of three languages.
type Dicts struct{ l [layout.NumLangs]list }

// Load indexes the embedded lists.
func Load() (*Dicts, error) {
	return &Dicts{l: [layout.NumLangs]list{
		layout.EN: newList(enData),
		layout.RU: newList(ruData),
		layout.UK: newList(ukData),
	}}, nil
}

// Lookup implements layout.Lookup.
func (d *Dicts) Lookup(l layout.Lang, w string) (float64, bool) {
	return d.l[l].get(w)
}
