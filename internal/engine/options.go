package engine

import (
	"bytes"
	"fmt"
	"image"
)

// The options screen gets lines for settings of the port. The original's
// cursor does not go there; each has a key. The first one goes where the
// original's screen is blank, the others below it.
const (
	optionsRow, optionsLeft, optionsRight = 15, 25, 57

	keyP = 0x19
)

// optionsKey does what a key does on the options screen, if it is one of ours.
func (e *Engine) optionsKey(code uint8) bool {
	switch code {
	case keyP:
		e.togglePlunger()
	case keyM:
		e.toggleMatrix()
	default:
		return false
	}
	return true
}

func (e *Engine) toggleMatrix() {
	e.matrixTop = !e.matrixTop
	value := "bottom"
	if e.matrixTop {
		value = "top"
	}
	e.set(matrixKey, value)
}

// optionsPicture draws the options screen with our lines.
func (e *Engine) optionsPicture(img *image.Paletted) *image.Paletted {
	pick := func(on bool, yes, no string) string {
		if on {
			return yes
		}
		return no
	}
	lines := [][2]string{
		{"PLUNGER (PRESS P)", pick(e.holdPlunger, "HOLD", "FIXED")},
		{"MATRIX (PRESS M)", pick(e.matrixTop, "TOP", "BOTTOM")},
	}
	v := e.m.VGA
	text := v.Text
	defer func() { v.Text = text }()
	v.Text = bytes.Clone(text)
	for range len(lines) - 1 {
		v.InsertRow(optionsRow)
	}
	for i, l := range lines {
		const width = optionsRight - optionsLeft
		v.Print(optionsRow+i, optionsLeft, fmt.Sprintf("%-*s%s", width-len(l[1]), l[0], l[1]))
	}
	return v.Picture(img)
}
