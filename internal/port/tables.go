package port

import "pinballillusions/internal/x86"

// Each table brings a module with its data and a few routines of its own: what
// it sets up for a game and for a ball, how it counts the bonus, and its video
// games. All addresses in module.at are from where the module lies.

// module is that of the table being played.
type module struct {
	*Game
	base uint32
	data *moduleData
}

type moduleData struct {
	count bonusData
	// where the routines are for a ball and the two of its video game
	setBall, begin, step uint32
	newGame, newBall     func(module)
	video                func(module) videoGame
}

// videoGame is one that runs on the display. Its step is a frame, and tells
// whether it is over.
type videoGame interface {
	begin()
	step() bool
}

const setGame = 0xB5 // where the routine for a new game is, on all tables

// By where the module's routine is that counts the bonus.
var modules = map[uint32]*moduleData{
	0x37AD: {
		count: bonusData{music: 0x11F75, flash: 0x3D5C, bonus: 0x3D86, times: 0x3DBA, half: true,
			digits: 0x3D5E, combos: 0x5750, total: 0x3D94, none: 0x3DA8},
		setBall: 0xB6, begin: 0x9A4E, step: 0x9B25,
		newBall: func(m module) { m.keepLamps(0x4502, 0x942E) },
		video:   func(m module) videoGame { return shooting{m, m.base + 0xA19F} },
	},
	0x381D: {
		count: bonusData{music: 0x1A910, flash: 0x3DBB, bonus: 0x3DE6, times: 0x3E1A, half: true,
			total: 0x3DF4, none: 0x3E08},
		setBall: 0xBB, begin: 0x9A10, step: 0x9B68,
		newGame: func(m module) { choice{m, m.base + 0x9D88}.reset() },
		newBall: func(m module) {
			m.keepLamps(0x40AA, 0x994A)
			c := choice{m, m.base + 0x9D88}
			c.colours(c.now())
		},
		video: func(m module) videoGame { return choice{m, m.base + 0x9D88} },
	},
	0x370D: {
		count: bonusData{music: 0x1EDD3, flash: 0x3CB4, bonus: 0x3CDE, times: 0x3D12,
			digits: 0x3CB6, combos: 0x494C, total: 0x3CEC, none: 0x3D00},
		setBall: 0xB6,
	},
	0x36D1: {
		count: bonusData{music: 0x195B1, flash: 0x3C05, bonus: 0x3C30, times: 0x3C64, half: true,
			digits: 0x3C07, combos: 0x55FC, total: 0x3C3E, none: 0x3C52},
		setBall: 0xB6, begin: 0x97ED, step: 0x9878,
		video: func(m module) videoGame { return corridor{m, m.base + 0xACB6} },
	},
}

// module finds the table's.
func (g *Game) module() (module, bool) {
	base := g.d32(g.vars()+resetTable) - setGame
	d, ok := modules[g.d32(g.vars()+bonusCount)-base]
	return module{g, base, d}, ok
}

func (m module) at(offset uint32) uint32 { return m.base + offset }

// TableRoutines lists the table's own ones, once a table is loaded.
func (g *Game) TableRoutines() []Routine {
	m, ok := g.module()
	if !ok {
		return nil
	}
	list := []Routine{{Addr: g.d32(g.vars() + bonusCount), Name: "countTable", Waits: true,
		Run: func() { m.showCount(m.data.count) }}}
	add := func(at uint32, name string, run func()) {
		list = append(list, Routine{Addr: m.at(at), Name: name, Run: run})
	}
	call := func(f func(module)) func() {
		return func() {
			if f != nil {
				f(m)
			}
		}
	}
	add(setGame, "newTableGame", call(m.data.newGame))
	add(m.data.setBall, "newTableBall", call(m.data.newBall))
	if m.data.video != nil {
		game := m.data.video(m)
		add(m.data.begin, "beginVideoGame", game.begin)
		list = append(list, Routine{Addr: m.at(m.data.step), Name: "stepVideoGame",
			Run:  func() { g.c.ZF = !game.step() },
			Flag: func(c *x86.CPU) bool { return c.ZF }})
	}
	return list
}

// tableRoutine runs one of the table's own.
func (g *Game) tableRoutine(addr uint32) {
	for _, r := range g.TableRoutines() {
		if r.Addr == addr {
			r.Run()
			return
		}
	}
	g.original(addr)
}

// keepLamps lights the lamps of the bonus factor that the player has kept, one
// for each two, and sets their counter to it.
func (m module) keepLamps(counter, lamp uint32) {
	v := m.vars()
	n := m.d16(m.record() + bonusTimes)
	if n == 0 {
		return
	}
	player := uint32(m.d16(v + playerBit))
	m.p16(m.at(counter)+counterNow+2*player, n/2)
	m.p16(m.at(counter)+counterAll+2*player, n/2)
	for l := m.at(lamp); n != 0; n -= 2 {
		m.set(l+lampOnToo, m.d8(v+playerMask))
		l = m.d32(l + lampNext)
	}
}

// bonusData is where a table has what its count shows.
type bonusData struct {
	music  uint32 // to play
	flash  uint32 // whether the factor is dark, and after it the flashes left
	bonus  uint32 // texts
	times  uint32 // the list of the factors' texts
	half   bool   // that has only the even ones
	digits uint32 // of the combos, 4; then the points, the text and its style
	combos uint32 // for each player, how many
	total  uint32
	none   uint32
}

// showCount shows the bonus with its factor, the combos and the sum, which it
// leaves in bonusSum.
func (m module) showCount(d bonusData) {
	const flashes = 8
	points := textStyle{158, 10, 4, alignCentre}
	v := m.vars()
	m.effect(m.at(d.music))
	sum := v + bonusSum
	m.p32(sum-8, m.d32(v+bonusScore-8))
	m.p32(sum-4, m.d32(v+bonusScore-4))
	flash := m.at(d.flash)
	m.p8(flash, 0)
	m.p8(flash+1, flashes)
	if m.d32(sum-8) != 0 || m.d32(sum-4) != 0 {
		for {
			m.clearDisplay()
			m.writeDecimal(points, m.record()+bonusEnd)
			m.print(m.at(d.bonus))
			if m.d8(flash) == 0 {
				m.showTimes(d)
			}
			m.showBonus(10)
			m.p8(flash, ^m.d8(flash))
			left := m.d8(flash+1) - 1
			m.p8(flash+1, left)
			if left == 0 {
				break
			}
		}
	}
	m.clearDisplay()
	if d.combos != 0 { // table 2 counts none
		if n := m.d16(m.at(d.combos) + 2*uint32(m.d16(v+playerBit))); n != 0 {
			m.countCombos(m.at(d.digits), n)
			m.writeDecimal(points, m.at(d.digits)+comboStyle)
			m.showBonus(100)
		}
	}
	m.clearDisplay()
	if m.d32(sum-8) == 0 && m.d32(sum-4) == 0 {
		m.print(m.at(d.none))
		m.showBonus(150)
		return
	}
	m.print(m.at(d.total))
	m.writeDecimal(points, sum)
	m.showBonus(100)
}

// showTimes writes the factor on both sides.
func (m module) showTimes(d bonusData) {
	n := int(m.s16(m.record() + bonusTimes))
	if d.half {
		n = int(uint16(n))/2 - 1
	} else {
		n -= 2
	}
	if n < 0 {
		return
	}
	text := m.d32(index(m.at(d.times), n, 4))
	for _, x := range []uint16{40, 280} {
		m.p16(text, x)
		m.print(text)
	}
}

// From the digits of the combos.
const (
	comboEach  = 0x0C // the end of what one is worth, where all begins
	comboStyle = 0x14 // the end of that, and the text
	comboText  = comboStyle + 8
)

// countCombos adds what n of them are worth and writes how many there are.
func (m module) countCombos(at uint32, n uint16) {
	m.p32(at+comboEach, 0)
	m.p32(at+comboEach+4, 0)
	for range n {
		m.addDecimal(at+comboStyle, at+comboEach)
	}
	m.addDecimal(m.vars()+bonusSum, at+comboStyle)
	const digits = 4
	for i := range uint32(digits) {
		m.p8(at+i, '0')
	}
	m.number(at+digits, n)
	first := uint32(0)
	for first < digits && m.d8(at+first) == '0' {
		first++
	}
	text := append([]byte{}, m.mem[at+first:at+digits]...)
	text = append(text, " COMBO"...)
	if n != 1 {
		text = append(text, 'S')
	}
	copy(m.mem[at+comboText:], append(text, 0))
	m.print(at + comboStyle)
}
