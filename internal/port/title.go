package port

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
)

// TitlePicture reads the intro's picture with the game's name from an
// imported game: 320x240 dots in four planes.
func TitlePicture(data string) (*image.RGBA, error) {
	const title, w, h, size = 1, 320, 240, 240 * introRow
	path := filepath.Join(data, "INTRO", "INTROPIX.MGL")
	file, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	at := 0
	if len(file) >= 4*title+4 {
		at = int(binary.LittleEndian.Uint32(file[4*title:]))
	}
	if at == 0 || at > len(file)-fullPictures-4*size {
		return nil, fmt.Errorf("invalid pictures %s", path)
	}
	colours, dots := file[at:][:fullPictures], file[at+fullPictures:]
	wide := func(x uint8) uint8 { return uint8(int(x&63) * 255 / 63) }
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := colours[3*int(dots[x%4*size+y*introRow+x/4]):]
			img.SetRGBA(x, y, color.RGBA{wide(c[0]), wide(c[1]), wide(c[2]), 0xFF})
		}
	}
	return img, nil
}
