//go:build js || android

package main

import (
	"embed"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed resources/list/*.svg resources/categories/*.svg
var artwork embed.FS

var illustrations = map[string]*ui.SVG{}

func vectorSource(path string) string {
	data, err := artwork.ReadFile("resources/" + path + ".svg")
	if err != nil {
		panic(err)
	}
	return string(data)
}

func listArt(key string) {
	img := illustrations[key]
	if img == nil {
		img = ui.MustParseSVG([]byte(vectorSource("list/" + key)))
		illustrations[key] = img
	}
	size := dim(30, 27)
	ui.Image(img).Style(s.Width(size), s.Height(size))
}

// Preserve the existing icon and color indices in local data and backups.
// Each SVG uses the violet palette as its editable source.
var categoryShapes = [...]string{"Screen", "Car", "Server", "Cup", "Training", "Passport", "Folder"}
var categoryColors = [...][4]string{
	{"#6550BD", "#9375EE", "#BDAAFF", "#E8E2FF"},
	{"#2666BC", "#499BF2", "#8DCAFF", "#DAF2FF"},
	{"#107F77", "#26B597", "#74DEC2", "#D1F6EA"},
	{"#AE5F2C", "#EF9C46", "#FFC574", "#FFE9CA"},
	{"#BF4766", "#EE7993", "#FFACC2", "#FFE1EB"},
	{"#497568", "#72A492", "#A3CFBA", "#DFF2E7"},
}
var categoryArt [len(categoryShapes)][len(categoryColors)]*ui.SVG

func drawCategory(shape, shade, size int) {
	img := categoryArt[shape][shade]
	if img == nil {
		svg := vectorSource("categories/" + categoryShapes[shape])
		for i, src := range categoryColors[0] {
			svg = strings.ReplaceAll(svg, src, categoryColors[shade][i])
		}
		img = ui.MustParseSVG([]byte(svg))
		categoryArt[shape][shade] = img
	}
	ui.Image(img).Style(s.Width(size), s.Height(size))
}
