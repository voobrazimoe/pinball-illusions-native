package port

// The sound driver has one far entry that takes a function's number, and the
// CD is asked through MSCDEX. The host answers both.

import "encoding/binary"

// Variables of the program.
const (
	driverEntry  = 0x98A0 // a far pointer
	musicPaused  = 0x9C6B
	moduleVolume = 0x9CA0 // now, and before the pause
	cdVolume     = 0x9CA4 // the same
	jingleEnded  = 0x9CE5 // the driver sets it
	nextModule   = 0x9CE6 // to start when the track ends: order and slot
	trackFrames  = 0x9DBD // that the track still plays
	trackNow     = 0x9DC1
	trackPlays   = 0x9DC5
	jinglePlays  = 0x9DC6
	soundRank    = 0x9F86 // of the effect that plays

	moduleFull = 0x100
	cdFull     = 0xC0

	endsAlone = 1 // of a level: the track is timed,
	mutesCD   = 4 // the jingle silences the CD
)

// Functions of the driver.
const (
	drvInit   = 0x00
	drvStart  = 0x01
	drvPause  = 0x02 // and goes on
	drvSilent = 0x03
	drvLoad   = 0x04
	drvUnload = 0x05
	drvPoll   = 0x06 // tells the program of a jingle's end
	drvSample = 0x07
	drvPlay   = 0x08
	drvRaw    = 0x09
	drvJingle = 0x0A
	drvEnd    = 0x0B
	drvVolume = 0x0C
	drvTicks  = 0x0D // since drvStart
	drvFrame  = 0x0E // calls a routine once per frame,
	drvScreen = 0x0F // another in the retrace,
	drvEnded  = 0x11 // and one when a jingle has ended
	drvBusy   = 0x12
)

func (g *Game) driver(function uint32) { g.driverAt(driverEntry, function) }

func (g *Game) driverAt(entry, function uint32) {
	c := g.c
	c.EAX = function
	c.Push(uint32(c.CS))
	c.Push(0)
	c.CallFar(c.CSB + entry)
}

// paused does what the driver must not disturb.
func (g *Game) paused(f func()) {
	g.driver(drvPause)
	f()
	g.driver(drvPause)
}

func (g *Game) setModuleVolume(v uint16) {
	g.p16(moduleVolume, v)
	g.c.SetBX(v)
	g.driver(drvVolume)
}

// playModule starts one at a place in it, as the main music or as a jingle.
func (g *Game) playModule(function uint32, order, slot uint16) {
	g.c.SetBX(order)
	g.c.SetCX(slot)
	g.driver(function)
}

// voiceFree tells whether an effect of this rank may play (9F5Ch). The
// original takes over the rank even if it may not.
func (g *Game) voiceFree(rank uint16) bool {
	g.c.SetDL(effectVoice)
	g.driver(drvBusy)
	free := g.c.EAX == 0 || rank >= g.d16(soundRank)
	g.p16(soundRank, rank)
	return free
}

const effectVoice = 4

// Of an effect's record.
const (
	soundPriority = 0x02
	soundVolume   = 0x04
	soundNote     = 0x06
	soundSize     = 0x08
	soundSlot     = 0x12 // of a module's sample
	soundSample   = 0x14
	soundData     = 0x16
)

// sound plays the effect that the record at a describes (9F2Ch).
func (g *Game) sound(a uint32) {
	g.p32(regA0, a)
	if !g.voiceFree(g.d16(a + soundPriority)) {
		return
	}
	c := g.c
	c.SetFS(c.DS)
	c.SetDL(effectVoice)
	c.ESI = g.d32(a + soundData)
	c.ECX = uint32(g.d16(a + soundSize))
	c.SetBL(g.d8(a + soundNote))
	c.SetBH(g.d8(a + soundVolume))
	g.driver(drvRaw)
}

// moduleSound plays a sample of a module (9F88h).
func (g *Game) moduleSound(a uint32) {
	g.p32(regA0, a)
	if !g.voiceFree(g.d16(a + soundPriority)) {
		return
	}
	c := g.c
	c.SetDL(effectVoice)
	c.SetCL(g.d8(a + soundSample))
	c.SetCH(g.d8(a + soundSlot))
	c.SetBL(g.d8(a + soundNote))
	c.SetBH(g.d8(a + soundVolume))
	g.driver(drvSample)
}

// Requests to the CD, in the program's memory. DOS only sees a copy.
const (
	cdStop       = 0x35E94
	cdPlay       = 0x35EA1
	cdPlayFrom   = cdPlay + 0x0E
	cdPlayCount  = cdPlay + 0x12
	cdControl    = 0x35EDC
	cdRequest    = 25 * 4
	cdDrive      = 0x3631B
	cdTracks     = 0x35F1B // where they start: frame, second and minute
	framesSecond = 75
)

func (g *Game) askCD(request uint32) {
	const pmax, segments = 0x93, 0x13
	c := g.c
	es := c.ES
	c.SetAH(segments)
	c.Int(pmax)
	copy(c.Mem[c.Base(c.AX()):], g.mem[request:request+cdRequest])
	c.SetES(es)
	c.SetBX(0)
	c.SetCX(g.d16(cdDrive))
	c.SetAX(0x1510)
	c.Int(0x2F)
}

// controlCD asks the CD's driver to read or write some of its settings. The
// data are behind the request; DOS gives an answer in its copy.
func (g *Game) controlCD(command uint8, data, size uint16) (answer []byte) {
	const pmax, segments = 0x93, 0x13
	g.p8(cdControl+2, command)
	g.p16(cdControl+0x12, size)
	g.c.SetAH(segments)
	g.c.Int(pmax)
	copied := g.c.Base(g.c.AX())
	g.p16(cdControl+0x10, g.c.BX())
	g.p16(cdControl+0x0E, data)
	g.askCD(cdControl)
	return g.c.Mem[copied+uint32(data):][:size]
}

const cdRead, cdWrite = 3, 12

// setCDVolume does that for both channels (35C09h).
func (g *Game) setCDVolume(v uint8) {
	const data = 0x1A
	g.p8(cdControl+data+4, v)
	g.p8(cdControl+data+2, v)
	g.controlCD(cdWrite, data, 9)
}

// lockCD keeps the drive closed (35B7Dh).
func (g *Game) lockCD(on bool) {
	const data = 0x23
	lock := uint8(0)
	if on {
		lock = 1
	}
	g.p8(cdControl+data+1, lock)
	g.controlCD(cdWrite, data, 2)
}

// readTracks asks for the drive, and where its tracks start (35B52h, 35C58h).
func (g *Game) readTracks() {
	const disc, track = 0x26, 0x2D // data
	g.c.SetBX(0)
	g.c.SetAX(0x1500)
	g.c.Int(0x2F)
	g.p16(cdDrive, g.c.CX())
	answer := g.controlCD(cdRead, disc, 7)
	for t, last := uint32(answer[1]), uint32(answer[2]); t <= last; t++ {
		g.p8(cdControl+track+1, uint8(t))
		answer := g.controlCD(cdRead, track, 7)
		g.p32(cdTracks+4*t, binary.LittleEndian.Uint32(answer[2:]))
	}
}

// cdFrame counts the CD's frames to a place (35E65h).
func cdFrame(place uint32) uint32 {
	return (place>>16*60+place>>8&0xFF)*framesSecond + place&0xFF
}

// startTrack plays one of the CD, and gives its length in the CD's frames
// (35DDCh).
func (g *Game) startTrack(track uint32) uint32 {
	const noEnd = 0x32200 // 3 minutes 34 seconds for the last track
	from, to := g.d32(cdTracks+4*track), g.d32(cdTracks+4*track+4)
	count := cdFrame(noEnd)
	if int32(to) >= 0 {
		count = cdFrame(to) - cdFrame(from)
	}
	g.p32(cdPlayFrom, from)
	g.p32(cdPlayCount, count)
	g.askCD(cdPlay)
	return count
}

// playTrack plays one for a table and sets when it ends (9D83h).
func (g *Game) playTrack(track uint32) {
	g.p32(trackNow, track)
	g.askCD(cdStop)
	count := g.startTrack(track)
	if g.d8(g.vars()+musicLevel)&endsAlone != 0 {
		g.p32(trackFrames, uint32(uint64(count)*uint64(g.d16(refresh))/framesSecond))
	}
}

func (g *Game) cdMusic(volume uint8) {
	g.p8(cdVolume, volume)
	g.setCDVolume(volume)
}

// countTrack waits for the end of a track, which then starts again or is
// followed by the module (9CEAh).
func (g *Game) countTrack() {
	left := g.d32(trackFrames) - 1
	g.p32(trackFrames, left)
	switch {
	case left != 0:
	case g.d8(musicPaused) == 0xFF:
		g.p32(trackFrames, 1)
	case g.d16(nextModule) == 0:
		g.paused(func() {
			g.askCD(cdStop)
			g.playTrack(g.d32(trackNow))
		})
	default:
		g.p8(trackPlays, 0)
		g.paused(func() {
			g.cdMusic(0)
			order := g.d16(nextModule)
			g.p16(nextModule, 0)
			g.playModule(drvPlay, order, g.d16(nextModule+2))
			g.setModuleVolume(moduleFull)
		})
	}
}

// musicFrame starts what music was asked for (298EFh, 9DC7h).
func (g *Game) musicFrame() {
	const host = 0x9DC7 // changes the order
	g.c.Hook(host)
	g.countTrack()
	v := g.vars()
	if g.d8(jingleEnded) == 0xFF {
		g.p8(jingleEnded, 0)
		g.p8(jinglePlays, 0)
		if g.d8(trackPlays) == 0xFF {
			g.p8(v+musicLevel, g.d8(v+musicLevel+1))
			g.paused(func() { g.cdMusic(cdFull) })
			g.setModuleVolume(0)
		}
	}
	order, slot := g.d16(v+musicPosition), g.d16(v+musicRow)
	if track := g.d16(v + musicTrack); track != 0 && g.d8(jinglePlays) != 0xFF {
		g.p8(trackPlays, 0xFF)
		g.paused(func() {
			g.p16(nextModule, order)
			g.p16(nextModule+2, slot)
			g.p16(v+musicStart, 0)
			g.p16(v+musicTrack, 0)
			g.playTrack(uint32(track))
			g.cdMusic(cdFull)
			g.setModuleVolume(0)
		})
	}
	switch start := g.s16(v + musicStart); {
	case start < 0:
		g.p8(trackPlays, 0)
		g.paused(func() {
			g.cdMusic(0)
			g.p32(trackFrames, 0xFFFFFFFF)
		})
		g.playModule(drvPlay, order, slot)
		g.setModuleVolume(moduleFull)
	case start > 0:
		g.p8(jinglePlays, 0xFF)
		if g.d8(v+musicLevel)&mutesCD != 0 {
			g.paused(func() { g.cdMusic(0) })
		}
		g.setModuleVolume(moduleFull)
		g.playModule(drvJingle, order, slot)
	}
	g.p16(v+musicStart, 0)
	g.driver(drvPoll)
}

// startDriver loads the driver and the table's modules (9AB9h).
func (g *Game) startDriver() {
	const (
		name    = 0x98A8
		modules = 0x98D5 // the names of both
		second  = 0x98E9
	)
	c := g.c
	c.EDX = name
	g.service(pmaxFiles, driverName)
	g.loadDriver(name, driverFile, driverEntry)
	g.callback(drvEnded, onJingleEnd)

	for i, name := range []uint32{modules, second} {
		if i == 1 && g.d8(tableNumber) == oneModule {
			break
		}
		c.SetES(c.DS)
		c.SetBL(uint8(i))
		c.EDX = name
		g.driver(drvLoad)
	}
	g.playModule(drvPlay, 1, 0)
}

// loadDriver loads the driver and puts a far pointer to it at entry.
func (g *Game) loadDriver(name, file, entry uint32) {
	g.load(name, file)
	g.c.SetBX(g.d16(file))
	g.c.SetDX(0x409A) // as code
	g.c.ECX = 0
	g.service(pmaxSystem, copySelector)
	g.p32(entry, 0)
	g.p16(entry+4, g.c.AX())
	g.driverAt(entry, drvInit) // the original passes services that the host's needs not
}

// Routines that the driver calls.
const (
	onFrame     = 0xB99C
	onRetrace   = 0xB9B9
	onJingleEnd = 0x9CD4
)

func (g *Game) callback(function, routine uint32) {
	g.c.SetES(g.c.CS)
	g.c.EDX = routine
	g.driver(function)
}

// startMusic starts the driver's timer and the table's first music (9B92h).
func (g *Game) startMusic() {
	const (
		firstMusic = 0xF470 // points to a record: its track and level
		moduleTo   = 0x9BE5 // the host starts the module instead of the track
	)
	g.callback(drvFrame, onFrame)
	g.c.ECX = g.d32(frameTimer)
	g.callback(drvScreen, onRetrace)
	g.setModuleVolume(0)
	first := g.d32(firstMusic)
	g.p8(g.vars()+musicLevel, g.d8(first+10))
	g.p16(nextModule, 0)
	if !g.c.Hook(moduleTo) {
		g.playTrack(uint32(g.d16(first + 8)))
	}
	g.p16(soundRank, 0)
	g.p8(musicPaused, 0)
	g.c.ECX = 3
	g.driver(drvStart)
}

// stopDriver ends all sound (9FB1h).
func (g *Game) stopDriver() {
	g.paused(func() { g.askCD(cdStop) })
	g.driver(drvSilent)
	for i := range uint8(2) {
		if i == 1 && g.d8(tableNumber) == oneModule {
			break
		}
		g.c.SetBL(i)
		g.driver(drvUnload)
	}
	g.driver(drvEnd)
	g.c.SetBX(g.d16(driverSelector))
	g.service(pmaxSystem, dropSelector)
}

// stopMusic silences it for a pause, and goOnMusic brings it back (9C6Ch,
// 9CA6h).
func (g *Game) stopMusic() {
	g.p8(musicPaused, 0xFF)
	g.p16(moduleVolume+2, g.d16(moduleVolume))
	g.setModuleVolume(0)
	g.p8(cdVolume+1, g.d8(cdVolume))
	g.paused(func() { g.setCDVolume(0) })
}

func (g *Game) goOnMusic() {
	g.p8(musicPaused, 0)
	g.paused(func() { g.setCDVolume(g.d8(cdVolume + 1)) })
	if g.d16(moduleVolume+2) != 0 {
		g.setModuleVolume(moduleFull)
	}
}

// soundRoutines are those of this file, as the original's code calls them.
func (g *Game) soundRoutines() []Routine {
	return []Routine{
		{Addr: 0x09C6C, Name: "stopMusic", Run: g.stopMusic},
		{Addr: 0x09CA6, Name: "goOnMusic", Run: g.goOnMusic},
		{Addr: 0x09F2C, Name: "sound", Run: func() { g.sound(g.d32(regA0)) }},
		{Addr: 0x09F88, Name: "moduleSound", Run: func() { g.moduleSound(g.d32(regA0)) }},
		{Addr: 0x298EF, Name: "musicFrame", Run: g.musicFrame},
	}
}
