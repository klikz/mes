//go:build linux

package labelprint

import (
	"os"
	"strings"
	"testing"
)

// consola tanlanganda Ubuntu'da Inconsolata (oddiy va qalin) topilishi kerak.
func TestConsolaFallsBackToInconsolata(t *testing.T) {
	wd, _ := os.Getwd()
	t.Chdir("../..") // backend: fonts/ shu yerda
	defer t.Chdir(wd)
	if resolveBundledFont("consola/CONSOLA.TTF") != "" || resolveBundledFont("consola/consola.ttf") != "" {
		t.Skip("haqiqiy Consolas o'rnatilgan")
	}
	path := resolveLabelFontFamily("consola")
	for weight, suffix := range map[string]string{"normal": "Inconsolata-Regular.ttf", "bold": "Inconsolata-Bold.ttf"} {
		got := resolveLabelFontPath(path, weight)
		if !strings.HasSuffix(got, suffix) {
			t.Fatalf("%s: %s", weight, got)
		}
		if _, err := loadParsedFont(got); err != nil {
			t.Fatal(err)
		}
	}
}
