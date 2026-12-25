// Command pngtogif combines Playwright screenshots into an animated GIF.
package main

import (
	"flag"
	"image"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"sort"

	xdraw "golang.org/x/image/draw"
)

func main() {
	dir := flag.String("dir", "", "directory containing *.png frames")
	out := flag.String("out", "demo.gif", "output gif")
	width := flag.Int("width", 960, "output width")
	delay := flag.Int("delay", 80, "frame delay in 1/100s")
	flag.Parse()
	entries, err := os.ReadDir(*dir)
	if err != nil {
		panic(err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".png" {
			files = append(files, filepath.Join(*dir, e.Name()))
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		panic("no png frames")
	}
	anim := &gif.GIF{LoopCount: 0}
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			panic(err)
		}
		src, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			panic(err)
		}
		h := src.Bounds().Dy() * *width / src.Bounds().Dx()
		dst := image.NewRGBA(image.Rect(0, 0, *width, h))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		pal := image.NewPaletted(dst.Bounds(), palette.Plan9)
		draw.Draw(pal, pal.Bounds(), dst, image.Point{}, draw.Src)
		anim.Image = append(anim.Image, pal)
		anim.Delay = append(anim.Delay, *delay)
	}
	f, err := os.Create(*out)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := gif.EncodeAll(f, anim); err != nil {
		panic(err)
	}
}
