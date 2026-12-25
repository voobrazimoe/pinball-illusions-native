package vga

import (
	"bytes"
	"math/rand"
	"testing"
)

// TestPicture compares the pictures with ones that are read pixel by pixel,
// for registers and memory of any kind.
func TestPicture(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	v := New()
	for p := range v.Planes {
		r.Read(v.Planes[p][:])
	}
	r.Read(v.attr[:])
	for n := range 300 {
		v.crtc[0x0C], v.crtc[0x0D] = byte(r.Int()), byte(r.Int())
		v.crtc[0x13], v.crtc[0x18] = byte(r.Int()), byte(r.Int())
		v.crtc[1], v.attr[0x13] = byte(r.Intn(100)), byte(r.Intn(8))
		v.attr[0x10], v.attr[0x12] = byte(r.Intn(2)<<5), byte(r.Intn(16))
		v.gfx[5], v.seq[4] = byte(r.Intn(2)<<6), byte(r.Intn(2)<<3)
		planar, chained := v.gfx[5]&0x40 == 0, v.seq[4]&8 != 0
		img := v.Picture(nil)

		c, shift := &v.crtc, int(v.attr[0x13]>>1&3)
		if planar {
			shift = int(v.attr[0x13] & 7)
		}
		scan := (int(c[9]&31) + 1) << (c[9] >> 7)
		split := int(c[0x18]) | int(c[7])&0x10<<4 | int(c[9]&0x40)<<3
		pitch, start := int(c[0x13])*2, int(c[0x0C])<<8|int(c[0x0D])
		if chained {
			pitch, start = pitch*4, start*4
		}
		want := make([]byte, 0, len(img.Pix))
		for y := range img.Rect.Dy() {
			row, pan := start+y*pitch, shift
			if y*scan > split {
				row = (y - split/scan - 1) * pitch
				if v.attr[0x10]&0x20 != 0 {
					pan = 0
				}
			}
			for x := range img.Rect.Dx() {
				k := x + pan
				switch {
				case planar:
					i := byte(0)
					for p := range v.Planes {
						i |= v.Planes[p][(row+k>>3)&0xFFFF] >> (7 - k&7) & 1 << p
					}
					want = append(want, v.attr[i&v.attr[0x12]]&63)
				case chained:
					want = append(want, v.Planes[k&3][(row+k)&0xFFFC])
				default:
					want = append(want, v.Planes[k&3][(row+k>>2)&0xFFFF])
				}
			}
		}
		if !bytes.Equal(img.Pix, want) {
			t.Fatalf("picture %d differs (planar %v, chained %v)", n, planar, chained)
		}
	}
}
