package vga

import "pinballillusions/internal/archive"

// Archive is the card's state but for the text memory, which is the machine's.
func (v *VGA) Archive(a *archive.Archive) {
	for i := range v.Planes {
		a.Fixed(v.Planes[i][:])
	}
	for _, p := range [][]byte{v.DAC[:], v.latch[:], v.seq[:], v.gfx[:], v.crtc[:], v.attr[:]} {
		a.Fixed(p)
	}
	archive.Number(a, &v.seqAt, &v.gfxAt, &v.crAt, &v.attrAt, &v.misc, &v.status, &v.mode)
	archive.Number(a, &v.dacWrite, &v.dacRead)
	a.Flag(&v.attrData)
}
