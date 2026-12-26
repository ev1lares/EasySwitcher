// Package layout holds the platform-independent core: physical-key tables for
// the English (US), Russian and Ukrainian layouts and the rule that decides
// whether a typed word was entered in the wrong layout.
package layout

import (
	"strings"
	"unicode"
)

// Lang is a keyboard layout language.
type Lang int

const (
	EN Lang = iota
	RU
	UK
	NumLangs
)

func (l Lang) String() string {
	switch l {
	case EN:
		return "EN"
	case RU:
		return "RU"
	case UK:
		return "UK"
	}
	return "??"
}

// Code is the short label shown to the user (UA for Ukrainian).
func (l Lang) Code() string {
	if l == UK {
		return "UA"
	}
	return l.String()
}

// FromLangID maps a Windows LANGID (or the low word of an HKL) to a Lang.
func FromLangID(id uint16) (Lang, bool) {
	switch id & 0x3ff {
	case 0x09:
		return EN, true
	case 0x19:
		return RU, true
	case 0x22:
		return UK, true
	}
	return 0, false
}

// Key is one physical key press: a set-1 scan code plus the effective shift
// state (Shift xor CapsLock for letters).
type Key struct {
	Scan  uint16
	Shift bool
}

type keyDef struct {
	scan  uint16
	chars [NumLangs][2]rune // [lang][shift]
}

func kd(scan uint16, en, enS, ru, ruS, uk, ukS rune) keyDef {
	return keyDef{scan, [NumLangs][2]rune{{en, enS}, {ru, ruS}, {uk, ukS}}}
}

var defs = []keyDef{
	kd(0x29, '`', '~', 'ё', 'Ё', 'ґ', 'Ґ'),
	kd(0x10, 'q', 'Q', 'й', 'Й', 'й', 'Й'),
	kd(0x11, 'w', 'W', 'ц', 'Ц', 'ц', 'Ц'),
	kd(0x12, 'e', 'E', 'у', 'У', 'у', 'У'),
	kd(0x13, 'r', 'R', 'к', 'К', 'к', 'К'),
	kd(0x14, 't', 'T', 'е', 'Е', 'е', 'Е'),
	kd(0x15, 'y', 'Y', 'н', 'Н', 'н', 'Н'),
	kd(0x16, 'u', 'U', 'г', 'Г', 'г', 'Г'),
	kd(0x17, 'i', 'I', 'ш', 'Ш', 'ш', 'Ш'),
	kd(0x18, 'o', 'O', 'щ', 'Щ', 'щ', 'Щ'),
	kd(0x19, 'p', 'P', 'з', 'З', 'з', 'З'),
	kd(0x1A, '[', '{', 'х', 'Х', 'х', 'Х'),
	kd(0x1B, ']', '}', 'ъ', 'Ъ', 'ї', 'Ї'),
	kd(0x1E, 'a', 'A', 'ф', 'Ф', 'ф', 'Ф'),
	kd(0x1F, 's', 'S', 'ы', 'Ы', 'і', 'І'),
	kd(0x20, 'd', 'D', 'в', 'В', 'в', 'В'),
	kd(0x21, 'f', 'F', 'а', 'А', 'а', 'А'),
	kd(0x22, 'g', 'G', 'п', 'П', 'п', 'П'),
	kd(0x23, 'h', 'H', 'р', 'Р', 'р', 'Р'),
	kd(0x24, 'j', 'J', 'о', 'О', 'о', 'О'),
	kd(0x25, 'k', 'K', 'л', 'Л', 'л', 'Л'),
	kd(0x26, 'l', 'L', 'д', 'Д', 'д', 'Д'),
	kd(0x27, ';', ':', 'ж', 'Ж', 'ж', 'Ж'),
	kd(0x28, '\'', '"', 'э', 'Э', 'є', 'Є'),
	kd(0x2C, 'z', 'Z', 'я', 'Я', 'я', 'Я'),
	kd(0x2D, 'x', 'X', 'ч', 'Ч', 'ч', 'Ч'),
	kd(0x2E, 'c', 'C', 'с', 'С', 'с', 'С'),
	kd(0x2F, 'v', 'V', 'м', 'М', 'м', 'М'),
	kd(0x30, 'b', 'B', 'и', 'И', 'и', 'И'),
	kd(0x31, 'n', 'N', 'т', 'Т', 'т', 'Т'),
	kd(0x32, 'm', 'M', 'ь', 'Ь', 'ь', 'Ь'),
	kd(0x33, ',', '<', 'б', 'Б', 'б', 'Б'),
	kd(0x34, '.', '>', 'ю', 'Ю', 'ю', 'Ю'),
}

var byScan map[uint16]*keyDef

func init() {
	byScan = make(map[uint16]*keyDef, len(defs))
	for i := range defs {
		byScan[defs[i].scan] = &defs[i]
	}
}

// IsWordKey reports whether the scan code can be part of a word. Keys that
// are punctuation in English but letters in Russian/Ukrainian are included.
func IsWordKey(scan uint16) bool { _, ok := byScan[scan]; return ok }

// IsLetterInEN reports whether the key is a letter in the English layout.
func IsLetterInEN(scan uint16) bool {
	d, ok := byScan[scan]
	if !ok {
		return false
	}
	r := d.chars[EN][0]
	return r >= 'a' && r <= 'z'
}

// IsLetter reports whether the key produces a letter in layout l (CapsLock
// only affects such keys).
func IsLetter(scan uint16, l Lang) bool {
	d, ok := byScan[scan]
	return ok && unicode.IsLetter(d.chars[l][0])
}

// Render turns physical keys into text as typed in layout l.
func Render(keys []Key, l Lang) string {
	var sb strings.Builder
	for _, k := range keys {
		d, ok := byScan[k.Scan]
		if !ok {
			continue
		}
		i := 0
		if k.Shift {
			i = 1
		}
		sb.WriteRune(d.chars[l][i])
	}
	return sb.String()
}

// Lookup returns the Zipf frequency of a lower-case word in language l.
type Lookup func(l Lang, word string) (float64, bool)

// Result is the outcome of Decide.
type Result struct {
	Switch bool
	Target Lang
	Core   int    // number of leading keys that are converted
	Text   string // converted text of the first Core keys
	Typed  string // the word as typed (first Core keys, current layout)
}

const (
	maxTrail = 2
	minGap   = 1.0 // a word known in two languages wins only if clearly more frequent in one
)

// minCurrent is how frequent a very short word must be to count as a real
// word of the current layout. Word lists contain abbreviations such as "yt"
// (YouTube); those must not block the conversion of "yt" -> "не".
func minCurrent(n int) float64 {
	switch {
	case n <= 2:
		return 4.0
	case n == 3:
		return 3.2
	}
	return 0
}

// shortWords are real RU/UK interjections and particles that are too rare in
// the frequency lists to pass minCurrent but must never be "fixed" (for
// example "ща" would otherwise turn into the English "of").
var shortWords = map[string]bool{
	"ща": true, "ой": true, "ай": true, "ух": true, "ох": true, "эх": true, "ах": true,
	"ну": true, "уж": true, "ли": true, "же": true, "бы": true, "ага": true, "угу": true,
	"ого": true, "ех": true,
}

func minZipf(n int) float64 {
	if n <= 2 {
		return 4.5
	}
	return 3.0
}

// Decide decides whether the word made of keys, typed in layout cur, should be
// re-typed in another layout. skip may veto a word (exceptions list); it gets
// the lower-case typed text. When the word is valid in two other languages
// (e.g. RU and UK), prefer breaks the tie if it is one of them; pass a value
// >= NumLangs for no preference.
func Decide(keys []Key, cur Lang, look Lookup, skip func(string) bool, prefer Lang) Result {
	n := len(keys)
	if n < 2 {
		return Result{}
	}
	// Trailing English punctuation (",", ".", ";" ...) may be sentence
	// punctuation rather than part of the word.
	maxT := 0
	if cur == EN {
		for maxT < maxTrail && maxT < n-2 && !IsLetterInEN(keys[n-1-maxT].Scan) {
			maxT++
		}
	}
	typed0 := strings.ToLower(Render(keys, cur))
	if skip != nil && skip(typed0) {
		return Result{}
	}
	// If the word, with or without trailing punctuation, is a real word in the
	// current layout: leave it alone.
	for t := 0; t <= maxT; t++ {
		core := keys[:n-t]
		if len(core) < 1 {
			continue
		}
		w := strings.ToLower(Render(core, cur))
		if z, ok := look(cur, w); ok && z >= minCurrent(len([]rune(w))) {
			return Result{}
		}
		if cur != EN && shortWords[w] {
			return Result{}
		}
		if skip != nil && skip(w) {
			return Result{}
		}
	}
	for t := 0; t <= maxT; t++ {
		core := keys[:n-t]
		if len(core) < 2 {
			break
		}
		type cand struct {
			l Lang
			z float64
		}
		var cands []cand
		for l := Lang(0); l < NumLangs; l++ {
			if l == cur {
				continue
			}
			w := strings.ToLower(Render(core, l))
			if z, ok := look(l, w); ok && z >= minZipf(len(core)) {
				cands = append(cands, cand{l, z})
			}
		}
		if len(cands) == 0 {
			continue
		}
		pick := cands[0]
		for _, c := range cands[1:] {
			if c.z > pick.z {
				pick = c
			}
		}
		if len(cands) > 1 {
			// clearly more frequent in one language: take it; otherwise
			// fall back to the language the user used last.
			clear := true
			for _, c := range cands {
				if c.l != pick.l && pick.z-c.z < minGap {
					clear = false
				}
			}
			if !clear {
				found := false
				for _, c := range cands {
					if c.l == prefer {
						pick, found = c, true
					}
				}
				if !found {
					return Result{}
				}
			}
		}
		tl := pick.l
		return Result{
			Switch: true, Target: tl, Core: len(core),
			Text:  Render(core, tl),
			Typed: Render(core, cur),
		}
	}
	return Result{}
}

// Single-letter words that exist as real words (conjunctions, prepositions,
// pronoun "я"). Used only for one-key words, where a dictionary lookup is
// too noisy.
var singleWords = [NumLangs]string{RU: "явксоуиа", UK: "явзуоіай"}

// DecideSingle decides about a one-letter word. ctx is the language of the
// previous word in the same sentence (NumLangs when unknown), prefer the
// RU/UK language used last. enabled says whether a language is switched on.
//
//   - EN layout: z, d, ... become я, в, ... when the previous word was RU/UK;
//     with no context only "z" (never an English word) becomes "я".
//   - RU/UK layout: "ш" (the key of English "I") becomes "I" unless the
//     previous word was RU/UK.
func DecideSingle(k Key, cur, ctx, prefer Lang, enabled func(Lang) bool, skip func(string) bool) Result {
	typed := Render([]Key{k}, cur)
	low := strings.ToLower(typed)
	if skip != nil && skip(low) {
		return Result{}
	}
	if cur == EN {
		if low == "a" || low == "i" || ctx == EN {
			return Result{}
		}
		target := ctx
		if target >= NumLangs {
			if low != "z" {
				return Result{}
			}
			target = prefer
		}
		if target == EN || target >= NumLangs || !enabled(target) {
			return Result{}
		}
		text := Render([]Key{k}, target)
		r := []rune(strings.ToLower(text))
		if len(r) != 1 || !strings.ContainsRune(singleWords[target], r[0]) {
			return Result{}
		}
		return Result{Switch: true, Target: target, Core: 1, Text: text, Typed: typed}
	}
	if Render([]Key{{Scan: k.Scan}}, EN) != "i" || ctx == RU || ctx == UK || !enabled(EN) {
		return Result{}
	}
	return Result{Switch: true, Target: EN, Core: 1, Text: "I", Typed: typed}
}
