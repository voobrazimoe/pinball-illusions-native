package port

// corridor is the game of table 4: the player stands in a ring of eight
// corridors, in which others come closer, goes on at their own pace, and turns
// to face them.
type corridor struct {
	module
	a uint32
}

// From a. Each corridor holds a byte: the low four bits are how near its
// visitor is, the high ones which it is. Those of the ring's ends follow and
// go before it, for what is seen beside.
const (
	ringArrow   = 0x00 // which arrow shows, in bytes of ringArrows
	ringBusy    = 0x02 // someone is there that is worth points
	ringBefore  = 0x03
	ringCells   = 0x04
	ringAfter   = 0x0C
	ringFrame   = 0x14
	ringPause   = 0x15 // frames in which nobody comes
	ringSpeed   = 0x16 // of the steps
	ringTurning = 0x17 // of the turn, or 0
	ringMoves   = 0x18 // of the visitors
	ringPlace   = 0x1A // on the way
	ringFacing  = 0x1C // a corridor,
	ringAngle   = 0x1D // and 128ths of the way to the next one
	ringStage   = 0x1E // an index of ringStages
	ringKind    = 0x1F
	ringChance  = 0x20 // a random number
	ringQuits   = 0x22
	ringWait    = 0x23 // frames until the visitors move
	ringSides   = 0x24 // where the five corridors in view are
	ringOver    = 0x2E
	ringFilm    = 0x30 // pictures over all, with the routine for when they end
	ringLeft    = 0x2F // frames of it
	ringStages  = 0x44 // time between moves, speed, kind
	ringPoints1 = 0x8C // the end of them
	ringPoints2 = 0x94
	ringRise    = 0x94 // of the floor, for each place
	ringBend    = 0x297

	ringArrows   = 0xAC98 // from the module: picture and place
	ringLooks    = 0xAA98 // for each content of a corridor, its picture
	ringSizes    = 0xAA54 // for each distance: twice the margin, and the width
	ringText     = 0x90AE // scripts
	ringLost     = 0x90BA
	ringFilmQuit = 0x9A88
	ringFilmHit  = 0x9AEC
	ringFilmDone = 0x9BC8 // the routine for one that goes on after it
	soundQuit    = 0x1953D
	soundHurt    = 0x19557
	soundPoints  = 0x194A1

	corridors   = 8
	nearness    = 0x0F
	filmQuit    = 24 // frames
	filmHit     = 54
	restFrames  = 150
	pictureYou  = 0x11
	pictureWay  = 0x2C
	pictureRows = 16
)

func (r corridor) begin() {
	for i := range uint32(7) {
		r.p32(r.a+ringCells+4*i, 0)
	}
	r.p8(r.a+ringQuits, 0)
	r.p8(r.a+ringBusy, 0)
	r.p8(r.a+ringOver, 0)
	r.p8(r.a+ringWait, 1)
	r.random()
	r.clearTexts()
}

// random goes on with the random number, from the PC's timer.
func (r corridor) random() {
	r.c.Out(0x43, 0)
	timer := uint16(r.c.In(0x40)) << 8
	timer |= uint16(r.c.In(0x40))
	sum := uint32(r.d16(r.a+ringChance)) + uint32(timer)
	n := uint16(sum<<1) | uint16(sum>>16)
	n ^= r.d16(r.a + ringCells)
	r.p16(r.a+ringChance, n+r.d16(r.a+ringMoves))
}

func (r corridor) step() bool {
	if r.d32(r.a+ringFilm) != 0 {
		return r.film()
	}
	if r.d8(r.vars()+keyLast) == keyEnter && r.d8(r.a+ringQuits) == 0 {
		r.p8(r.a+ringQuits, 0xFF)
		r.startFilm(ringFilmQuit, filmQuit, soundQuit)
		return r.d8(r.a+ringOver) != 0
	}
	upper := r.c.Mem[r.layer(pictureLayer):][:pictureRows*displayWidth]
	for i := range upper {
		upper[i] = noDot
	}
	if n := r.d8(r.a + ringPause); n != 0 {
		r.p8(r.a+ringPause, n-1)
	}
	r.p8(r.a+ringFrame, r.d8(r.a+ringFrame)+1)
	place := r.d16(r.a+ringPlace) + uint16(r.d8(r.a+ringSpeed)>>1)
	r.p16(r.a+ringPlace, place&0x1FF)
	r.random()
	r.turn()
	r.pointArrow()
	wait := r.d8(r.a+ringWait) - 1
	r.p8(r.a+ringWait, wait)
	if wait == 0 {
		stage := r.a + ringStages + uint32(r.d8(r.a+ringStage))
		r.p8(r.a+ringWait, r.d8(stage))
		r.p8(r.a+ringSpeed, r.d8(stage+1))
		r.p8(r.a+ringKind, r.d8(stage+2))
		r.p32(r.a+ringMoves, r.d32(r.a+ringMoves)+1)
		r.visitors()
	}
	r.look()
	r.drawAll()
	return r.d8(r.a+ringOver) != 0
}

func (r corridor) startFilm(film uint32, frames uint8, sound uint32) {
	r.p8(r.a+ringLeft, frames)
	r.p32(r.a+ringFilm, r.at(film))
	r.effect(r.at(sound))
}

// film shows a picture of the one that runs, from its last one to its first.
func (r corridor) film() bool {
	film := r.d32(r.a + ringFilm)
	left := r.d8(r.a + ringLeft)
	r.p8(r.a+ringLeft, left-1)
	if left != 0 {
		r.putPicture(r.gamePicture(r.d32(film+4*uint32(left))), 0, 0, displayWidth, pictureRows, false)
		return false
	}
	r.p32(r.a+ringFilm, 0)
	if r.d32(film) != r.at(ringFilmDone) {
		r.show(r.at(ringLost))
		return true
	}
	for i := range uint32(corridors) { // those that cost the game go
		if c := r.a + ringCells + i; r.d8(c)&^nearness == 0 {
			r.p8(c, 0)
		}
	}
	r.p8(r.a+ringPause, restFrames)
	return false
}

// turn starts, continues or ends one.
func (r corridor) turn() {
	turning := r.d8(r.a + ringTurning)
	facing, angle := r.d8(r.a+ringFacing), r.d8(r.a+ringAngle)-turning
	if angle&0x7F != 0 {
		r.p8(r.a+ringAngle, angle&0x7F)
		return
	}
	if turning != 0 {
		if int8(turning) < 0 {
			facing++
		}
		r.p8(r.a+ringTurning, 0)
		r.p8(r.a+ringFacing, facing&7)
		r.p8(r.a+ringAngle, 0)
		return
	}
	speed := r.d8(r.a + ringSpeed)
	switch v := r.vars(); {
	case r.d8(v+leftOn) != 0:
		facing--
	case r.d8(v+rightOn) != 0:
		speed = -speed
	default:
		speed = 0
	}
	r.p8(r.a+ringTurning, speed)
	r.p8(r.a+ringFacing, facing&7)
	r.p8(r.a+ringAngle, (angle-speed)&0x7F)
}

// pointArrow picks the arrow to the first one who is worth points: whether to
// turn left or right, and how far.
func (r corridor) pointArrow() {
	const each = 6
	for i := range corridors {
		if r.d8(r.a+ringBefore+uint32(i))&^nearness == 0 {
			continue
		}
		r.p8(r.a+ringBusy, 0xFF)
		from, to := corridors-1-i, corridors-1-int(r.d8(r.a+ringFacing)+2)&7
		arrow := 0
		if from != to {
			arrow = 1
			if from > to {
				from, to = to, from
				arrow = 3
			}
			if to-from < corridors/2 {
				arrow++
			}
		}
		r.p16(r.a+ringArrow, uint16(arrow*each))
		return
	}
	r.p8(r.a+ringBusy, 0)
	r.p8(r.a+ringArrow, 0)
}

// visitors lets those come closer whose turn it is, and new ones come in.
func (r corridor) visitors() {
	before := r.a + ringBefore
	cell := r.a + ringCells
	r.p8(before, r.d8(cell+corridors-1))
	facing := r.d8(r.a+ringFacing) + 1
	if r.d8(r.a+ringAngle) >= 0x40 {
		facing++
	}
	ahead := uint32(facing & 7)
	moves := r.d16(r.a + ringMoves)
	put := func(who uint8) {
		r.p8(cell, who)
		cell++
	}
	for i := range uint32(corridors) {
		who := r.d8(cell)
		if who == 0 {
			put(r.visitor(before + i))
			continue
		}
		if who&nearness <= 7 && moves&1 != 0 { // far ones come at half the pace
			continue // the original stays at this corridor
		}
		who++
		if who&nearness != 0 {
			put(who)
			continue
		}
		put(0)
		if i == ahead {
			r.meet(who >> 4)
		}
	}
	r.p8(before, r.d8(before+corridors))
}

// visitor tells who comes into an empty corridor, if anyone.
func (r corridor) visitor(beside uint32) uint8 {
	const step = 0x5173
	sum := uint32(r.d16(r.a+ringChance)) + step
	n := uint16(sum) + uint16(sum>>16)
	r.p16(r.a+ringChance, n)
	switch {
	case n&7 != 0 || r.d8(beside)&nearness > 2:
		return 0
	case r.d8(r.a+ringBusy) == 0 && n&0x3000 != 0:
		r.p8(r.a+ringBusy, 0xFF)
		return 0x21 + r.d8(r.a+ringKind)
	case r.d8(r.a+ringPause) != 0:
		return 0
	}
	return 1
}

// meet is what happens when one gets to the player who looks at it.
func (r corridor) meet(who uint8) {
	switch who {
	case 1:
		r.startFilm(ringFilmHit, filmHit, soundHurt)
	case 3, 5:
		points := r.a + ringPoints1
		if who == 5 {
			points = r.a + ringPoints2
		}
		r.p8(r.a+ringStage, r.d8(r.a+ringStage)+4)
		r.effect(r.at(soundPoints))
		r.addDecimal(r.record()+8, points)
	case 7:
		r.show(r.at(ringText))
		r.p8(r.a+ringOver, 0xFF)
	}
}

// look works out where the corridors in view are.
func (r corridor) look() {
	r.p32(r.a+ringAfter, r.d32(r.a+ringCells))
	r.p32(r.a+ringAfter+4, r.d32(r.a+ringCells+4))
	bend := uint16(r.d8(r.a + ringBend + uint32(r.d8(r.a+ringAngle))))
	for i := range uint32(5) {
		r.p16(r.a+ringSides+2*i, uint16(i)*128-256-bend)
	}
}

func (r corridor) drawAll() {
	rise := r.d8(r.a + ringRise + uint32(r.d16(r.a+ringPlace)))
	if rows := int(int8(6 - rise)); rows > 0 {
		way := r.gamePicture(pictureWay + uint32(r.d16(r.a+ringMoves)&3))
		r.putPicture(way, 0, pictureRows-rows, displayWidth, rows, false)
	}
	seen := r.a + ringBefore + uint32(int32(int8(r.d8(r.a+ringFacing))))
	for _, i := range []uint32{0, 1, 3, 4, 2} {
		r.drawVisitor(r.d8(seen+i), int(r.s16(r.a+ringSides+2*i)), int(rise))
	}
	r.putPicture(r.gamePicture(pictureYou), 72, 8, 16, 16, true)
	r.p32(regBall, r.at(ringSizes))
	if arrow := uint32(r.d16(r.a + ringArrow)); r.d8(r.a+ringFrame)&3 != 0 && arrow != 0 {
		picture := r.d32(r.at(ringArrows) + arrow)
		r.putPicture(r.gamePicture(picture), int(r.d16(r.at(ringArrows)+arrow+4)), 0, 16, pictureRows, true)
		r.p32(regBall, picture) // the original leaves it there
	}
}

// drawVisitor draws one who is in a corridor at side.
func (r corridor) drawVisitor(who uint8, side, rise int) {
	picture := r.d32(r.at(ringLooks) + 4*uint32(who))
	if picture == 0 {
		return
	}
	near := int(who & nearness)
	size := r.at(ringSizes) + 4*uint32(near)
	width := int(r.s16(size+2)) - 8
	if width == 0 {
		return
	}
	hidden := (nearness - rise) >> (3 - near>>2) // rows behind the way's rise
	x := side*(near+18)/62 + 48 + int(uint32(int32(r.s16(size)))>>1)
	r.putPicture(r.gamePicture(picture)[hidden*width:], x, 0, width, pictureRows, true)
}
