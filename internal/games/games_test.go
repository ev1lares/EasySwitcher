package games

import "testing"

func TestParse(t *testing.T) {
	libs := ParseSteamLibraries("\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\"C:\\\\Program Files (x86)\\\\Steam\"\n\t}\n\t\"1\"\n\t{\n\t\t\"path\"\t\t\"D:\\\\SteamLibrary\"\n\t}\n}")
	if len(libs) != 2 || libs[1] != `D:\SteamLibrary` {
		t.Fatalf("libs=%q", libs)
	}
	n, d := ParseSteamManifest("\"AppState\"\n{\n\t\"appid\"\t\"570\"\n\t\"name\"\t\t\"Dota 2\"\n\t\"installdir\"\t\t\"dota 2 beta\"\n}")
	if n != "Dota 2" || d != "dota 2 beta" {
		t.Fatalf("%q %q", n, d)
	}
}

func TestInDir(t *testing.T) {
	if !InDir(`D:\SteamLibrary\steamapps\common\dota 2 beta\game\bin\dota2.exe`, `d:\steamlibrary\steamapps\common\dota 2 beta`) {
		t.Fatal("should match")
	}
	if InDir(`D:\SteamLibrary\steamapps\common\dota 2 beta2\x.exe`, `D:\SteamLibrary\steamapps\common\dota 2 beta`) {
		t.Fatal("prefix bug")
	}
}
