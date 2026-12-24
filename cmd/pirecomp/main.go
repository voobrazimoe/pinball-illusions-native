//go:build recomp

// Pirecomp runs the translated program without a window and writes the same
// dump as tools/oracle.py.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"hash/crc32"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
	"pinballillusions/internal/sound"
)

type key struct {
	frame int
	code  uint8
	down  bool
}

func parseKeys(s string) (keys []key, err error) {
	for _, k := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' }) {
		p := strings.Split(k, ":")
		if len(p) != 3 {
			return nil, fmt.Errorf("key %q is not FRAME:SCANCODE:1|0", k)
		}
		f, err := strconv.Atoi(p[0])
		if err != nil {
			return nil, err
		}
		c, err := strconv.ParseUint(p[1], 0, 8)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key{f, uint8(c), p[2] == "1"})
	}
	return keys, nil
}

func main() {
	log.SetFlags(0)
	game := flag.String("game", "game", "folder of the unpacked game")
	table := flag.Int("table", 1, "table, 1 to 4, or 0 for the intro and menu")
	frames := flag.Int("frames", 1000, "frames to run")
	keySpec := flag.String("keys", "", "comma list of FRAME:SCANCODE:1|0, by frame")
	dump := flag.String("dump", "", "file for a JSON line per frame")
	args := flag.String("args", "", "command line, \" /O\" for the options screen")
	record := flag.String("record", "", "saved options in hex, a byte each: balls, angle, scrolling, multiball, tilt, resolution")
	shots := flag.String("shots", "", "comma list of frames to save as pictures")
	mem := flag.String("mem", "", "FRAME:FILE, save the memory at a frame")
	out := flag.String("out", "build", "folder for the pictures")
	music := flag.String("music", "", "cd or mod: run with sound, unlike the oracle")
	wav := flag.String("wav", "", "file for the sound, with -music")
	flag.Parse()

	keys, err := parseKeys(*keySpec)
	if err != nil {
		log.Fatal(err)
	}
	m, err := dos.Load(*game, dos.Program{Bind: gen.BindProg, Modules: gen.Modules}, *table)
	if err != nil {
		log.Fatal(err)
	}
	m.Args = *args
	if m.Record, err = hex.DecodeString(*record); err != nil {
		log.Fatal(err)
	}
	var w *bufio.Writer
	if *dump != "" {
		f, err := os.Create(*dump)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		w = bufio.NewWriter(f)
		defer w.Flush()
	}
	var audio *dos.Audio
	var pcm []byte
	if *music != "" {
		if audio, err = m.NewAudio(*music == "cd"); err != nil {
			log.Fatal(err)
		}
		defer audio.Close()
	}
	playing := ""
	shot := map[string]bool{}
	for _, s := range strings.Split(*shots, ",") {
		shot[s] = true
	}
	memFrame, memFile, _ := strings.Cut(*mem, ":")
	m.OnFrame = func(m *dos.Machine) bool {
		n := strconv.Itoa(m.Frame)
		if audio != nil {
			p := audio.Render((m.Frame+1)*sound.Rate/70 - m.Frame*sound.Rate/70)
			if *wav != "" {
				pcm = append(pcm, p...)
			}
			if s := audio.String(); s != playing {
				playing = s
				fmt.Printf("frame %d: %s\n", m.Frame, s)
			}
		}
		if shot[n] {
			save(m, filepath.Join(*out, "shot_"+n+".png"))
		}
		if w != nil {
			video := crc32.NewIEEE()
			for i := range m.VGA.Planes {
				video.Write(m.VGA.Planes[i][:])
			}
			fmt.Fprintf(w, "{\"frame\": %d, \"mem\": \"%08x\", \"video\": \"%08x\", \"dac\": \"%08x\", \"cells\": \"%x\"}\n",
				m.Frame, crc32.ChecksumIEEE(m.Heap()), video.Sum32(), crc32.ChecksumIEEE(m.VGA.DAC[:]), m.Heap()[:64])
		}
		if n == memFrame {
			if err := os.WriteFile(memFile, m.Heap(), 0o644); err != nil {
				log.Fatal(err)
			}
		}
		for len(keys) > 0 && keys[0].frame <= m.Frame+1 {
			m.Key(keys[0].code, keys[0].down)
			keys = keys[1:]
		}
		return m.Frame < *frames
	}
	if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
		log.Printf("frame %d: %v", m.Frame, err)
		return
	}
	fmt.Println(m.Frame, "frames")
	if *wav != "" {
		if err := writeWAV(*wav, pcm); err != nil {
			log.Fatal(err)
		}
	}
}

// writeWAV writes 16-bit stereo.
func writeWAV(path string, pcm []byte) error {
	h := []byte("RIFF")
	h = binary.LittleEndian.AppendUint32(h, uint32(36+len(pcm)))
	h = append(h, "WAVEfmt \x10\x00\x00\x00\x01\x00\x02\x00"...)
	h = binary.LittleEndian.AppendUint32(h, sound.Rate)
	h = binary.LittleEndian.AppendUint32(h, sound.Rate*4)
	h = append(h, "\x04\x00\x10\x00data"...)
	h = binary.LittleEndian.AppendUint32(h, uint32(len(pcm)))
	return os.WriteFile(path, append(h, pcm...), 0o644)
}

func save(m *dos.Machine, path string) {
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, m.VGA.Picture(nil)); err != nil {
		log.Fatal(err)
	}
}
