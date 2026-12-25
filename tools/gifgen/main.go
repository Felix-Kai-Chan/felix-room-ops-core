// Command gifgen renders a terminal-style animated GIF from captured demo
// output. It keeps demo docs reproducible without requiring ffmpeg/vhs.
package main

import (
	"flag"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func main() {
	in := flag.String("in", "", "input text file")
	out := flag.String("out", "demo.gif", "output gif")
	width := flag.Int("width", 960, "image width")
	height := flag.Int("height", 540, "image height")
	linesPerFrame := flag.Int("lines", 22, "visible lines")
	flag.Parse()
	if *in == "" {
		panic("missing -in")
	}
	raw, err := os.ReadFile(*in)
	if err != nil {
		panic(err)
	}
	lines := wrap(strings.Split(string(raw), "\n"), *width-40)
	if len(lines) == 0 {
		lines = []string{"(empty demo output)"}
	}

	bg := color.RGBA{R: 13, G: 16, B: 22, A: 255}
	fg := color.RGBA{R: 226, G: 232, B: 240, A: 255}
	green := color.RGBA{R: 110, G: 231, B: 183, A: 255}
	amber := color.RGBA{R: 255, G: 196, B: 87, A: 255}
	red := color.RGBA{R: 255, G: 107, B: 107, A: 255}
	lineH := 19
	top := 24
	anim := &gif.GIF{}
	for step := 1; step <= len(lines); step++ {
		img := image.NewPaletted(image.Rect(0, 0, *width, *height), palette(bg, fg, green, amber, red))
		draw.Draw(img, img.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
		start := step - *linesPerFrame
		if start < 0 {
			start = 0
		}
		y := top
		for _, line := range lines[start:step] {
			c := fg
			trimmed := strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(trimmed, "$"):
				c = green
			case strings.Contains(trimmed, "PASS"), strings.Contains(trimmed, "OK"), strings.Contains(trimmed, "approve"):
				c = green
			case strings.Contains(trimmed, "ERROR"), strings.Contains(trimmed, "fail"), strings.Contains(trimmed, "stale"):
				c = red
			case strings.HasPrefix(trimmed, "#"), strings.HasPrefix(trimmed, ">"):
				c = amber
			}
			d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: basicfont.Face7x13, Dot: fixed.P(20, y)}
			d.DrawString(line)
			y += lineH
		}
		// Blinking prompt at the end.
		if step%2 == 0 {
			d := &font.Drawer{Dst: img, Src: image.NewUniform(green), Face: basicfont.Face7x13, Dot: fixed.P(20, y)}
			d.DrawString("$ _")
		}
		anim.Image = append(anim.Image, img)
		anim.Delay = append(anim.Delay, 18)
	}
	anim.LoopCount = 0
	file, err := os.Create(*out)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	if err := gif.EncodeAll(file, anim); err != nil {
		panic(err)
	}
}

func wrap(lines []string, px int) []string {
	var out []string
	for _, line := range lines {
		if line == "" {
			out = append(out, "")
			continue
		}
		for font.MeasureString(basicfont.Face7x13, line).Ceil() > px {
			cut := len(line) - 1
			for cut > 1 && font.MeasureString(basicfont.Face7x13, line[:cut]).Ceil() > px {
				cut--
			}
			out = append(out, line[:cut])
			line = "  " + line[cut:]
		}
		out = append(out, line)
	}
	return out
}

func palette(colors ...color.Color) color.Palette {
	p := make(color.Palette, 0, len(colors))
	for _, c := range colors {
		p = append(p, c)
	}
	return p
}
