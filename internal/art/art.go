// Package art provides the embedded artwork used by the desktop client.
package art

import (
	"embed"
	"image"
	"image/png"
)

//go:embed assets/*.png
var assets embed.FS

func load(name string) image.Image {
	f, err := assets.Open("assets/" + name + ".png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	pic, err := png.Decode(f)
	if err != nil {
		panic(err)
	}
	return pic
}

var icons = map[string]image.Image{
	"logo":  load("logo"),
	"动画/漫画": load("animation"),
	"知识":    load("knowledge"),
	"影视":    load("film"),
	"音乐":    load("music"),
	"鬼畜":    load("remix"),
	"文史":    load("history"),
	"游戏":    load("games"),
	"体育":    load("sports"),
}

// Icon returns shared read-only artwork for a topic, or the app logo for an unknown name.
func Icon(name string) image.Image {
	if pic := icons[name]; pic != nil {
		return pic
	}
	return icons["logo"]
}

var banner = load("banner")

// Banner returns the shared, transparent mascot illustration.
func Banner() image.Image { return banner }
