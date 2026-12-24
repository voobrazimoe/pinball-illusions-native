package sound

import (
	"encoding/binary"
	"errors"
)

// cell is one note of a pattern: note counts from 1 in the period table.
type cell struct{ note, sample, effect, param uint8 }

type sample struct {
	pcm        []int8
	volume     int
	fine       int // offset of the finetune in periods
	start, end int // the loop; end is 0 without one
}

type module struct {
	orders  [128]uint8
	length  int
	restart int
	cells   []cell // 4 per row, 64 rows per pattern
	samples [31]sample
}

func decode(d []byte) (*module, error) {
	const header = 1084
	if len(d) < header || string(d[1080:1084]) != "M.K." {
		return nil, errors.New("not a four-channel M.K. module")
	}
	m := &module{length: int(d[950]), restart: int(d[951] & 0x7F)}
	if m.length == 0 || m.length > len(m.orders) {
		return nil, errors.New("bad song length")
	}
	if m.restart >= m.length {
		m.restart = 0
	}
	patterns := 0
	for i, p := range d[952:1080] {
		m.orders[i] = p
		patterns = max(patterns, int(p)+1)
	}
	at := header + patterns*1024
	if at > len(d) {
		return nil, errors.New("truncated patterns")
	}
	byPeriod := map[uint16]uint8{}
	for i, p := range periods[:notes] {
		byPeriod[p] = uint8(i + 1)
	}
	for q := d[header:at]; len(q) > 0; q = q[4:] {
		period := binary.BigEndian.Uint16(q) & 0xFFF
		c := cell{note: byPeriod[period], sample: q[0]&0xF0 | q[2]>>4, effect: q[2] & 15, param: q[3]}
		if period != 0 && c.note == 0 || c.sample > 31 {
			c = cell{}
		}
		m.cells = append(m.cells, c)
	}
	for i := range m.samples {
		h := d[20+i*30:]
		word := func(at int) int { return int(binary.BigEndian.Uint16(h[at:])) * 2 }
		n := word(22)
		if n > len(d)-at {
			return nil, errors.New("truncated samples")
		}
		s := &m.samples[i]
		if n >= 3 {
			s.pcm = make([]int8, n)
			for j := range s.pcm {
				s.pcm[j] = int8(d[at+j])
			}
			s.volume = min(int(h[25]), 64)
			s.fine = int(h[24]&15) * notes
			if start, size := word(26), word(28); size > 2 && start+size <= n {
				s.start, s.end = start, start+size
			}
		}
		at += n
	}
	return m, nil
}
