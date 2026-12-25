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
	"fmt"

	"pinballillusions/internal/x86"
)

// Game is the program's memory with the routines on it.
type Game struct {
	c   *x86.CPU
	mem []byte // from the start of the program's data segment

	ballDots [4][]dot   // the pictures of the tables' balls
	pages    []menuPage // of the menu, while it runs

	// Paused is set while a table is paused, and Asking while it asks
	// whether to leave.
	Paused, Asking bool

	// AtRest, if set, runs whenever a table goes on with the routine of its
	// state: what is not in the program's memory then is in Archive.
	AtRest func()

	// Settings, if set, gives those that the host adds to the options.
	Settings func() []Setting
}

// Install puts the routines of this package in place of their translations, or
// in the empty place where there are none.
// base is where the program's data segment starts in memory.
func Install(c *x86.CPU, base uint32) *Game {
	g := &Game{c: c, mem: c.Mem[base:]}
	c.Ports = map[uint32]func(){}
	for _, r := range g.Routines() {
		c.Ports[r.Addr] = r.Run
	}
	const program = 0x2A3
	for addr, f := range map[uint32]func(){
		program: g.boot, onFrame: g.countFrame, onRetrace: g.moveScreen, onJingleEnd: func() { g.p8(jingleEnded, 0xFF) },
		menuOnFrame: g.countMenuFrame, menuOnRetrace: g.moveMenuScreen,
	} {
		c.Funcs[addr] = func() { f(); c.RetFar() }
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
	// Waits tells that it waits for the next frame.
	Waits bool
}

// Routines lists all of them.
func (g *Game) Routines() []Routine {
	of := func(f func(ball)) func() { return func() { f(ball{g, g.d32(regBall)}) } }
	list := []Routine{
		{Addr: 0x0046E, Name: "firstScores", Run: g.firstScores},
		{Addr: 0x0049A, Name: "loading", Run: g.loading},
		{Addr: 0x00753, Name: "findMode", Run: g.findMode},
		{Addr: 0x32F39, Name: "start", Run: func() { g.c.CF = !g.start() }, Waits: true},
		{Addr: 0x0757D, Name: "intro", Run: g.playIntro, Waits: true},
		{Addr: 0x07182, Name: "silentMenu", Run: g.silentMenu},
		{Addr: 0x04CFB, Name: "menu", Run: func() { g.c.SetAL(g.menu()) }, Waits: true},
		{Addr: 0x0A323, Name: "playTable", Run: func() { g.playTable(g.c.AL()) }, Waits: true},
		{Addr: 0x1023E, Name: "moveBalls", Run: g.moveBalls},
		{Addr: 0x104A5, Name: "flipperSounds", Run: g.flipperSounds},
		{Addr: 0x10540, Name: "touch", Run: of(func(b ball) { g.c.SF = !g.touch(b) }),
			Flag: func(c *x86.CPU) bool { return c.SF }},
		{Addr: 0x12C20, Name: "bounce", Run: of(g.bounce)},
		{Addr: 0x133BF, Name: "step", Run: g.step},
		{Addr: 0x144AD, Name: "controls", Run: g.controls},
		{Addr: 0x2A4F8, Name: "attract", Run: g.attract, Waits: true},
		{Addr: 0x2A976, Name: "setup", Run: g.setup, Waits: true},
		{Addr: 0x2AA90, Name: "names", Run: g.names, Waits: true},
		{Addr: 0x2B1DC, Name: "serve", Run: g.serve, Waits: true},
		{Addr: 0x2B716, Name: "tilt", Run: g.tilt, Waits: true},
		{Addr: 0x2B76E, Name: "play", Run: g.play, Waits: true},
		{Addr: 0x2BAD5, Name: "relaunch", Run: g.relaunch, Waits: true},
		{Addr: 0x2BB3E, Name: "again", Run: g.again, Waits: true},
		{Addr: 0x2BBC6, Name: "bonus", Run: g.bonus, Waits: true},
		{Addr: 0x2C1DA, Name: "zones", Run: g.zones},
		{Addr: 0x2C7FC, Name: "triggers", Run: g.triggers},
		{Addr: 0x2CB69, Name: "countDown", Run: g.countDown},
		{Addr: 0x2CBCF, Name: "waitTimers", Run: g.waitTimers},
		{Addr: 0x2ECCE, Name: "blink", Run: func() { g.blink(g.d32(regA2), g.d16(regD0)) }},
		{Addr: 0x2ED20, Name: "blinkLamps", Run: g.blinkLamps},
		{Addr: 0x2CD3C, Name: "mode", Run: g.mode},
		{Addr: 0x2D080, Name: "scripts", Run: g.scripts},
		{Addr: 0x2D916, Name: "reach", Run: func() { g.reach(g.d32(regA2)) }},
		{Addr: 0x2E8CD, Name: "openGoals", Run: g.openGoals},
		{Addr: 0x2EAC9, Name: "slides", Run: g.slides},
		{Addr: 0x2EDD8, Name: "blinkGroups", Run: g.blinkGroups},
		{Addr: 0x2F2AF, Name: "launch", Run: g.launch},
		{Addr: 0x2FBBF, Name: "addPoints", Run: func() { g.addPoints(g.d32(regA3)) }},
		{Addr: 0x2FD11, Name: "addScore", Run: func() { g.addScore(g.d32(regA3)) }},
		{Addr: 0x2FE8E, Name: "show", Run: func() { g.show(g.d32(regA0)) }},
		{Addr: 0x3007A, Name: "effect", Run: func() { g.effect(g.d32(regA0)) }},
		{Addr: 0x29A5A, Name: "toPlunger", Run: func() { g.toPlunger(ball{g, g.d32(0x10)}) }},
	}
	list = append(list, g.textRoutines()...)
	list = append(list, g.displayRoutines()...)
	list = append(list, g.drawRoutines()...)
	list = append(list, g.setupRoutines()...)
	return append(list, g.soundRoutines()...)
}

// The 68000's registers, which the original keeps in memory.
const (
	regA0   = 0x00
	regA1   = 0x04
	regA2   = 0x08
	regA3   = 0x0C
	regBall = 0x10 // A4, nearly always the ball
	regVars = 0x14 // A5, the variables
	regD0   = 0x20
	regD6   = 0x38
	regD7   = 0x3C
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

// run runs the routine that the program has at addr, with its arguments in the
// 68000's registers.
func (g *Game) run(addr uint32) {
	f := g.c.Ports[addr]
	if f == nil {
		f = g.ofTable(addr)
	}
	switch {
	case f != nil:
		f()
	case g.c.Funcs[addr] != nil: // a translation; some tests take ours away
		const back = 0xFFFFFFFF // is no routine
		g.c.Push(back)
		g.c.Call(addr)
		g.c.Resume(back)
	default:
		panic(fmt.Sprintf("no routine at %X", addr))
	}
}
