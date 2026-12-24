package install

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"os"
	"strings"
)

// The DOS extender pMAX keeps the game's files in ILLUSION.EXE, behind its
// loader: the number of files, the length of the directory, then for each file
// its name (every byte rotated left by 3, a 0 at the end), offset, size and
// packed size. See docs/disassembly.md.
const archiveAt = 0x5C50

var errArchive = errors.New("the archive in " + program + " is damaged")

type archived struct {
	name         string // with \ between folders
	at           int64
	size, packed uint32
}

// list reads the directory of the archive.
func list(f io.ReaderAt) ([]archived, error) {
	var head [4]byte
	if _, err := f.ReadAt(head[:], archiveAt); err != nil {
		return nil, errArchive
	}
	dir := make([]byte, binary.LittleEndian.Uint16(head[2:]))
	if _, err := f.ReadAt(dir, archiveAt+int64(len(head))); err != nil {
		return nil, errArchive
	}
	files := make([]archived, 0, binary.LittleEndian.Uint16(head[:]))
	for range cap(files) {
		var name strings.Builder
		for len(dir) > 0 && dir[0] != 0 {
			name.WriteByte(bits.RotateLeft8(dir[0], -3))
			dir = dir[1:]
		}
		if len(dir) < 13 {
			return nil, errArchive
		}
		file := archived{name.String(), archiveAt + int64(binary.LittleEndian.Uint32(dir[1:])),
			binary.LittleEndian.Uint32(dir[5:]), binary.LittleEndian.Uint32(dir[9:])}
		files, dir = append(files, file), dir[13:]
	}
	return files, nil
}

// filler tells whether a file is noise that only fills the CD, FILE1.DAT to
// FILE8.DAT.
func (a archived) filler() bool {
	base := a.name[strings.LastIndexByte(a.name, '\\')+1:]
	return strings.HasPrefix(base, "FILE") && strings.HasSuffix(base, ".DAT")
}

func (a archived) read(f io.ReaderAt) (data []byte, err error) {
	const most = 16 << 20 // no file of the game comes near it
	if a.size > most || a.packed > most || a.packed < 4 {
		return nil, errArchive
	}
	packed := make([]byte, a.packed)
	if _, err := f.ReadAt(packed, a.at+4); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	defer func() {
		if recover() != nil { // codes that lead nowhere
			data, err = nil, fmt.Errorf("%s: %w", a.name, errArchive)
		}
	}()
	return unpack(packed, int(a.size)), nil
}

// unpack undoes pMAX's NLZW: LZW with codes up to 1F3Eh, coded by an
// arithmetic coder that takes all codes of the dictionary as equally likely.
func unpack(packed []byte, size int) []byte {
	const (
		literals = 256
		full     = 0x1F3F
	)
	c := newCoder(packed)
	var before [full + 1]int16 // the code of a string without its last byte
	var last [full + 1]byte
	for i := range literals {
		before[i], last[i] = -1, byte(i)
	}
	out := make([]byte, 0, size+full)
	write := func(code int) (first byte) {
		from := len(out)
		for ; code >= 0; code = int(before[code]) {
			out = append(out, last[code])
		}
		for i, j := from, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
		return out[from]
	}
	for len(out) < size {
		next := literals
		previous := c.code(uint32(next))
		write(previous)
		for len(out) < size && next < full {
			// The coder counts the string that this code ends as known.
			code := c.code(uint32(next) + 1)
			var first byte
			if code == next {
				first = write(previous)
				out = append(out, first)
			} else {
				first = write(code)
			}
			before[next], last[next] = int16(previous), first
			previous = code
			next++
		}
	}
	return out[:size]
}

// coder is the arithmetic decoder, with the renormalization of the original.
type coder struct {
	in               []byte
	at               int // in bits
	low, high, value uint32
	pending          bool
}

func newCoder(in []byte) *coder {
	c := &coder{in: append(in[:len(in):len(in)], make([]byte, 16)...), at: 32, high: ^uint32(0)}
	c.value = binary.BigEndian.Uint32(in)
	return c
}

// code gives the next of n equally likely codes.
func (c *coder) code(n uint32) int {
	span := uint64(c.high-c.low) + 1
	if c.low == 0 && c.high == ^uint32(0) {
		span = 1 << 32
	}
	of := uint64(n)
	code := ((uint64(c.value-c.low)+1)*of - 1) / span
	low := c.low
	c.low = low + uint32(code*span/of)
	c.high = low + uint32((code+1)*span/of) - 1
	c.normalize()
	return int(code)
}

func (c *coder) shift(n int) {
	for range n {
		var bit uint32
		if i := c.at >> 3; i < len(c.in) {
			bit = uint32(c.in[i]>>(7-c.at&7)) & 1
		}
		c.at++
		c.value = c.value<<1 | bit
		c.low <<= 1
		c.high = c.high<<1 | 1
	}
}

func (c *coder) normalize() {
	for {
		if same := bits.LeadingZeros32(c.low ^ c.high); same != 0 {
			if c.pending {
				c.shift(1)
				c.pending = false
				continue
			}
			c.shift(same)
			return
		}
		n := bits.LeadingZeros32(^c.low<<1 | c.high<<1)
		if n == 0 {
			return
		}
		c.pending = true
		c.shift(n)
		const top = 1 << 31
		c.value ^= top
		c.high ^= top
		c.low ^= top
		return
	}
}

// openProgram opens ILLUSION.EXE in dir, if there is one, and its archive.
func openProgram(dir string) (*os.File, []archived, error) {
	f, err := os.Open(find(dir, program))
	if err != nil {
		return nil, nil, fmt.Errorf("%s is missing: choose the game's DOS or CD folder, a GOG installation or the GOG installer", program)
	}
	files, err := list(f)
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, files, nil
}
