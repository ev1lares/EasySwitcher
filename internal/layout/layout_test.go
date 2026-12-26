package layout_test

import (
	"testing"

	"easyswitcher/internal/dict"
	. "easyswitcher/internal/layout"
)

var dicts *dict.Dicts

func init() {
	d, err := dict.Load()
	if err != nil {
		panic(err)
	}
	dicts = d
}

// typeAs returns the keys that produce s in layout l.
func typeAs(t *testing.T, s string, l Lang) []Key {
	var keys []Key
	for _, r := range s {
		found := false
		for scan := uint16(0); scan < 0x40 && !found; scan++ {
			if !IsWordKey(scan) {
				continue
			}
			for sh := 0; sh < 2; sh++ {
				k := Key{scan, sh == 1}
				if []rune(Render([]Key{k}, l))[0] == r {
					keys = append(keys, k)
					found = true
					break
				}
			}
		}
		if !found {
			t.Fatalf("cannot type %q in %v", string(r), l)
		}
	}
	return keys
}

func decide(t *testing.T, typed string, cur Lang) Result {
	return Decide(typeAs(t, typed, cur), cur, dicts.Lookup, nil, NumLangs)
}

func TestSwitch(t *testing.T) {
	cases := []struct {
		typed  string
		cur    Lang
		want   bool
		target Lang
		text   string
	}{
		{"ghbdtn", EN, true, RU, "привет"},
		{"руддщ", RU, true, EN, "hello"},
		{"ghbdsn", EN, true, UK, "привіт"},
		{"привыт", RU, true, UK, "привіт"},
		{"ghbdtn,", EN, true, RU, "привет"},
		{"Ghbdtn", EN, true, RU, "Привет"},
		{"hello", EN, false, 0, ""},
		{"ok", EN, false, 0, ""},
		{"hi", EN, false, 0, ""},
		{"yt", EN, false, 0, ""}, // не exists in RU and UK -> ambiguous without a preference
		{"привет", RU, false, 0, ""},
		{"привіт", UK, false, 0, ""},
		{"vfvf", EN, false, 0, ""}, // мама exists in RU and UK -> ambiguous
		{"kubectl", EN, false, 0, ""},
		{"end.", EN, false, 0, ""},
		{"[jxe", EN, false, 0, ""}, // хочу exists in RU and UK
		{"ntcn", EN, false, 0, ""}, // тест exists in RU and UK
		{"cgfcb,j", EN, true, RU, "спасибо"},
	}
	for _, c := range cases {
		r := decide(t, c.typed, c.cur)
		if r.Switch != c.want || (c.want && (r.Target != c.target || r.Text != c.text)) {
			t.Errorf("%q in %v: got %+v, want switch=%v target=%v text=%q", c.typed, c.cur, r, c.want, c.target, c.text)
		}
	}
}

func TestSkip(t *testing.T) {
	keys := typeAs(t, "ghbdtn", EN)
	r := Decide(keys, EN, dicts.Lookup, func(w string) bool { return w == "ghbdtn" }, NumLangs)
	if r.Switch {
		t.Fatal("exception was ignored")
	}
}

func TestCoreWithTrailing(t *testing.T) {
	r := decide(t, "ghbdtn,", EN)
	if r.Core != 6 {
		t.Fatalf("core=%d want 6", r.Core)
	}
}

func TestPrefer(t *testing.T) {
	// "не" exists in both RU and UK; the language used last wins.
	keys := typeAs(t, "не", RU)
	for _, c := range []struct{ prefer, want Lang }{{RU, RU}, {UK, UK}} {
		r := Decide(keys, EN, dicts.Lookup, nil, c.prefer)
		if !r.Switch || r.Target != c.want || (c.want == RU && r.Text != "не") {
			t.Errorf("prefer %v: got %+v", c.prefer, r)
		}
	}
	if r := Decide(keys, EN, dicts.Lookup, nil, NumLangs); r.Switch {
		t.Errorf("no preference should stay ambiguous, got %+v", r)
	}
}

func TestSingle(t *testing.T) {
	all := func(Lang) bool { return true }
	cases := []struct {
		name     string
		cur, ctx Lang
		typed    string
		want     string // "" = no switch
	}{
		{"z alone", EN, NumLangs, "z", "я"},
		{"Z alone", EN, NumLangs, "Z", "Я"},
		{"d alone untouched", EN, NumLangs, "d", ""},
		{"d after RU", EN, RU, "d", "в"},
		{"s after UK", EN, UK, "s", "і"},
		{"a stays", EN, RU, "a", ""},
		{"i stays", EN, RU, "i", ""},
		{"z after EN", EN, EN, "z", ""},
		{"ш to I", RU, NumLangs, "ш", "I"},
		{"ш after EN", UK, EN, "ш", "I"},
		{"ш after RU", RU, RU, "ш", ""},
		{"я stays", RU, NumLangs, "я", ""},
	}
	for _, c := range cases {
		ks := typeAs(t, c.typed, c.cur)
		if len(ks) != 1 {
			t.Fatalf("%s: bad keys", c.name)
		}
		r := DecideSingle(ks[0], c.cur, c.ctx, RU, all, nil)
		got := ""
		if r.Switch {
			got = r.Text
		}
		if got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestShortWordsKept(t *testing.T) {
	for _, w := range []string{"ща", "ой", "ну", "ага"} {
		if r := decide(t, w, RU); r.Switch {
			t.Errorf("%q must stay, got switch to %v %q", w, r.Target, r.Text)
		}
	}
}
