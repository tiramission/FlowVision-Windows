package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestIsFontFile(t *testing.T) {
	for _, name := range []string{"LXGWNeoXiHei.ttf", "Font.OTF", "Font.ttc"} {
		if !isFontFile(name) {
			t.Fatalf("%s should be a font file", name)
		}
	}
	for _, name := range []string{"README.md", "LICENSE.md", "font.woff2", "font.zip"} {
		if isFontFile(name) {
			t.Fatalf("%s should not be a font file", name)
		}
	}
}

func TestFontFamilyNameReadsTheShippedFont(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("resources", "fonts", "LXGWNeoXiHei.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fontFamilyName(data); got != "LXGW Neo XiHei" {
		t.Fatalf("fontFamilyName = %q, want LXGW Neo XiHei", got)
	}
	if got := fontFamilyName([]byte("not a font")); got != "" {
		t.Fatalf("fontFamilyName of non-font = %q, want empty", got)
	}
}

func TestInterfaceFontStartsEmpty(t *testing.T) {
	prev := interfaceFont()
	setInterfaceFont("")
	defer setInterfaceFont(prev)
	if interfaceFont() != "" {
		t.Fatal("interface font should be unset until a font is registered")
	}
}

func TestLoadInterfaceFontsRegistersTheShippedFamily(t *testing.T) {
	dir := filepath.Join("resources", "fonts")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		t.Skip("no shipped fonts in resources/fonts")
	}
	prev := interfaceFont()
	setInterfaceFont("")
	defer setInterfaceFont(prev)

	loaded := loadInterfaceFonts([]string{dir})
	if len(loaded) == 0 {
		t.Fatal("no shipped fonts were registered")
	}
	if got := interfaceFont(); got != "LXGW Neo XiHei" {
		t.Fatalf("interface font = %q, want LXGW Neo XiHei", got)
	}
	found := false
	for _, f := range ui.FontFamilies() {
		if f.Name == "LXGW Neo XiHei" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("registered family %q is not available to text", "LXGW Neo XiHei")
	}
}
