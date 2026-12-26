package dict

import (
	"testing"

	"easyswitcher/internal/layout"
)

func TestLookup(t *testing.T) {
	d, _ := Load()
	for _, c := range []struct {
		l    layout.Lang
		w    string
		want bool
	}{
		{layout.EN, "hello", true}, {layout.RU, "привет", true}, {layout.UK, "привіт", true},
		{layout.EN, "zzzzqq", false}, {layout.RU, "ёёё", false}, {layout.UK, "", false},
	} {
		z, ok := d.Lookup(c.l, c.w)
		if ok != c.want || (ok && z <= 0) {
			t.Errorf("%v %q: ok=%v z=%v", c.l, c.w, ok, z)
		}
	}
	// every word in the file must be found (sortedness check)
	for l, li := range d.l {
		for i := 0; i+1 < len(li.off); i += 997 {
			line := li.data[li.off[i]:li.off[i+1]]
			tab := 0
			for line[tab] != '\t' {
				tab++
			}
			if _, ok := li.get(string(line[:tab])); !ok {
				t.Fatalf("lang %d: %q not found", l, line[:tab])
			}
		}
	}
}
