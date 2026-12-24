package sound

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestDriver runs the player beside the original SB16.SDR in unicorn
// (tools/sdroracle.py) over the modules of all tables.
func TestDriver(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	for table := 1; table <= 4; table++ {
		for seed := 1; seed <= 3; seed++ {
			t.Run(fmt.Sprintf("table%d/seed%d", table, seed), func(t *testing.T) {
				t.Parallel()
				want, err := exec.Command("python3", "../../tools/sdroracle.py", dir, strconv.Itoa(table), "20000", strconv.Itoa(seed)).Output()
				if err != nil {
					t.Fatal(err)
				}
				compare(t, filepath.Join(dir, "DATA", fmt.Sprintf("S%03d", table)), string(want))
			})
		}
	}
}

func compare(t *testing.T, dir, want string) {
	d := New()
	for i, name := range []string{"MUSIC.MOD", "MUSIC2.MOD"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if os.IsNotExist(err) && i > 0 {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Load(i, b); err != nil {
			t.Fatal(err)
		}
	}
	d.Start()
	last, ticks := "", 0
	for s := bufio.NewScanner(strings.NewReader(want)); s.Scan(); {
		line := s.Text()
		f := numbers(line[2:])
		if line[0] == 'C' {
			last = line
			if f[0] == 8 {
				d.Play(f[1], f[2])
			} else {
				d.Jingle(f[1], f[2])
			}
			continue
		}
		d.nextTick()
		ticks++
		got := []int{d.at.order, d.at.row, int(d.at.speed), flag(d.jingle), flag(d.Ended())}
		same := true
		for i := range got {
			same = same && got[i] == f[i]
		}
		for i := range d.voices {
			v := &d.voices[i]
			w := f[5+3*i:]
			step := int(v.step * Rate / 44100 >> 16)
			got = append(got, v.period, v.volume, step)
			// the original divides twice in whole numbers
			same = same && v.period == w[0] && v.volume == w[1] && step-w[2] <= 3 && w[2]-step <= 3
		}
		if !same {
			t.Fatalf("tick %d after %q:\n got %v\nwant %v", ticks, last, got, f)
		}
	}
	if ticks == 0 {
		t.Fatal("nothing compared")
	}
}

func numbers(s string) (n []int) {
	for _, f := range strings.Fields(s) {
		v, _ := strconv.Atoi(f)
		n = append(n, v)
	}
	return n
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

// song is a module with one pattern per order and a looped sample 1.
func song(set func(cell func(order, row, voice int, b [4]byte))) []byte {
	const patterns = 4
	d := make([]byte, 1084+patterns*1024+64)
	copy(d[1080:], "M.K.")
	d[950] = patterns
	for i := range patterns {
		d[952+i] = byte(i)
	}
	binary.BigEndian.PutUint16(d[20+22:], 32)
	d[20+25] = 64
	binary.BigEndian.PutUint16(d[20+28:], 32)
	for i := range 64 {
		d[len(d)-64+i] = 100
	}
	set(func(order, row, voice int, b [4]byte) { copy(d[1084+order*1024+row*16+voice*4:], b[:]) })
	return d
}

func level(pcm []byte) (left, right int) {
	return int(int16(binary.LittleEndian.Uint16(pcm[len(pcm)-4:]))), int(int16(binary.LittleEndian.Uint16(pcm[len(pcm)-2:])))
}

func TestEffectTakesAndGivesBack(t *testing.T) {
	d := New()
	note := [4]byte{856 >> 8, 856 & 0xFF, 0x10, 0}
	if err := d.Load(0, song(func(cell func(int, int, int, [4]byte)) {
		cell(0, 0, 3, note)
		cell(1, 0, 3, note)
	})); err != nil {
		t.Fatal(err)
	}
	d.Start()
	d.Play(0, 0)
	if l, r := level(d.Render(2 * tick)); l != 6400 || r != 0 {
		t.Fatalf("the note plays at %d, %d", l, r)
	}
	pcm := make([]byte, 2000)
	for i := range pcm {
		pcm[i] = 50
	}
	d.Raw(4, pcm, 1, 32)
	if !d.Busy(4) {
		t.Fatal("the effect does not play")
	}
	d.SetVolume(0)
	if l, r := level(d.Render(tick)); l != 1600 || r != 1600 {
		t.Fatalf("the effect plays at %d, %d", l, r)
	}
	d.SetVolume(256)
	d.Render(Rate)
	if l, r := level(d.Render(1)); d.Busy(4) || l != 0 || r != 0 {
		t.Fatalf("after the effect: busy %v, %d, %d", d.Busy(4), l, r)
	}
	d.Play(0, 1)
	if l, _ := level(d.Render(2 * tick)); l != 6400 {
		t.Fatalf("the next note plays at %d", l)
	}
}

func TestJingleReturns(t *testing.T) {
	d := New()
	if err := d.Load(0, song(func(cell func(int, int, int, [4]byte)) {
		cell(2, 3, 0, [4]byte{0, 0, 0xB, 2})
	})); err != nil {
		t.Fatal(err)
	}
	d.Start()
	d.Play(0, 1)
	d.Render(20 * tick)
	was := d.at
	d.Jingle(0, 2)
	d.Render(18 * tick)
	if d.at.order != 2 || d.Ended() {
		t.Fatalf("the jingle is at %+v", d.at)
	}
	d.Play(0, 3) // only where to return
	d.Render(tick)
	if !d.Ended() || d.Ended() {
		t.Fatal("the end is not told once")
	}
	d.Render(6 * tick)
	if d.jingle || d.at.order != 3 || was.order != 1 {
		t.Fatalf("back at %+v", d.at)
	}
}
