// Package port is the game written by hand in Go, routine by routine. It
// works on the memory of the original program, so that each routine can take
// the place of its translation (tools/x86go.py) and be checked against it.
//
// The original is a 68000 program that was turned into 386 code by a tool.
// Names and structure follow what the code does; the addresses are those of
// ILLUSION.386.
package port

import (
	"encoding/binary"

	"pinballillusions/internal/x86"
)

// Game is the program's memory with the routines on it.
type Game struct {
	c   *x86.CPU
	mem []byte // from the start of the program's data segment
}

// Install puts the routines of this package in place of their translations.
// base is where the program's data segment starts in memory.
func Install(c *x86.CPU, base uint32) *Game {
	g := &Game{c: c, mem: c.Mem[base:]}
	c.Ports = map[uint32]func(){}
	for _, r := range g.Routines() {
		c.Ports[r.Addr] = r.Run
	}
	return g
}

// Routine is one that replaces its translation.
type Routine struct {
	Addr uint32
	Name string
	Run  func()
	// Flag, if set, is what callers test after it.
	Flag func(c *x86.CPU) bool
}

// Routines lists all of them.
func (g *Game) Routines() []Routine {
	of := func(f func(ball)) func() { return func() { f(ball{g, g.d32(regBall)}) } }
	return []Routine{
		{Addr: 0x1023E, Name: "moveBalls", Run: g.moveBalls},
		{Addr: 0x104A5, Name: "flipperSounds", Run: g.flipperSounds},
		{Addr: 0x10540, Name: "touch", Run: of(func(b ball) { g.c.SF = !g.touch(b) }),
			Flag: func(c *x86.CPU) bool { return c.SF }},
		{Addr: 0x12C20, Name: "bounce", Run: of(g.bounce)},
		{Addr: 0x133BF, Name: "step", Run: g.step},
		{Addr: 0x144AD, Name: "controls", Run: g.controls},
		{Addr: 0x29A5A, Name: "toPlunger", Run: func() { g.toPlunger(ball{g, g.d32(0x10)}) }},
	}
}

// The 68000's registers, which the original keeps in memory.
const (
	regA0   = 0x00
	regA1   = 0x04
	regA3   = 0x0C
	regBall = 0x10 // A4, nearly always the ball
	regVars = 0x14 // A5, the variables
	regEnd  = 0x40
)

func (g *Game) d8(a uint32) uint8        { return g.mem[a] }
func (g *Game) d16(a uint32) uint16      { return binary.LittleEndian.Uint16(g.mem[a:]) }
func (g *Game) s16(a uint32) int16       { return int16(g.d16(a)) }
func (g *Game) d32(a uint32) uint32      { return binary.LittleEndian.Uint32(g.mem[a:]) }
func (g *Game) p8(a uint32, v uint8)     { g.mem[a] = v }
func (g *Game) p16(a uint32, v uint16)   { binary.LittleEndian.PutUint16(g.mem[a:], v) }
func (g *Game) p32(a uint32, v uint32)   { binary.LittleEndian.PutUint32(g.mem[a:], v) }
func (g *Game) big16(a uint32) uint16    { return binary.BigEndian.Uint16(g.mem[a:]) }
func (g *Game) big32(a uint32) uint32    { return binary.BigEndian.Uint32(g.mem[a:]) }
func index(a uint32, i, size int) uint32 { return a + uint32(int32(i*size)) }

// vars is where the variables of a table are.
func (g *Game) vars() uint32 { return g.d32(regVars) }

// original runs a routine that is not ported yet, with its arguments in the
// 68000's registers.
func (g *Game) original(addr uint32) {
	const back = 0xFFFFFFFF // is no routine
	g.c.Push(back)
	g.c.Call(addr)
}

// sound plays the effect that the record at a describes.
func (g *Game) sound(a uint32) {
	g.p32(regA0, a)
	g.original(0x9F2C)
}
