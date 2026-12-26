package config

import (
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	p := filepath.Join(t.TempDir(), "data", "settings.json")
	st := Open(p)
	before := st.Get()
	st.Update(func(s *Settings) { s.AddWord("  GG "); s.AddApp(`C:\Games\Dota\dota2.exe`); s.Langs["RU"] = false })
	if before.HasWord("gg") || !before.Langs["RU"] {
		t.Fatal("old snapshot must not change")
	}
	cur := st.Get()
	if !cur.HasWord("gg") || !cur.HasApp("DOTA2.EXE") || cur.Langs["RU"] {
		t.Fatalf("update lost: %+v", cur)
	}
	again := Open(p).Get()
	if !again.HasWord("gg") || again.Langs["RU"] || len(again.Apps) != 1 {
		t.Fatalf("reload mismatch: %+v", again)
	}
	st.Update(func(s *Settings) { s.RemoveWord("GG"); s.RemoveApp("dota2.exe") })
	if st.Get().HasWord("gg") || st.Get().HasApp("dota2.exe") {
		t.Fatal("remove failed")
	}
}
