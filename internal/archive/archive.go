// Package archive writes the state of a running game and reads it back. A type
// names its parts to an Archive in one function, which serves both ways.
package archive

import (
	"encoding/binary"
	"errors"
)

// ErrDamaged is that what is read does not fit the state.
var ErrDamaged = errors.New("the state is damaged")

// Archive takes parts of a state or, made by Reader, sets them.
type Archive struct {
	data    []byte
	reading bool
	err     error
}

// Writer writes over the memory of old, which may be nil.
func Writer(old []byte) *Archive { return &Archive{data: old[:0]} }

// Reader gives back what a Writer wrote.
func Reader(data []byte) *Archive { return &Archive{data: data, reading: true} }

// Reading tells whether the parts are set.
func (a *Archive) Reading() bool { return a.reading }

// Data is what was written.
func (a *Archive) Data() []byte { return a.data }

// Err is why reading failed. Parts after that are left as they are.
func (a *Archive) Err() error { return a.err }

// Done is Err, or that not everything was read.
func (a *Archive) Done() error {
	if a.err == nil && a.reading && len(a.data) != 0 {
		a.err = ErrDamaged
	}
	return a.err
}

func (a *Archive) take(n int) []byte {
	if a.err != nil || n < 0 || n > len(a.data) {
		a.err = ErrDamaged
		return nil
	}
	p := a.data[:n]
	a.data = a.data[n:]
	return p
}

// Fixed is memory of a length that both sides know.
func (a *Archive) Fixed(p []byte) {
	if !a.reading {
		a.data = append(a.data, p...)
		return
	}
	copy(p, a.take(len(p)))
}

// Integer is any of the types that Number takes.
type Integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

// Number is one or more integers of a type.
func Number[T Integer](a *Archive, parts ...*T) {
	for _, p := range parts {
		if !a.reading {
			a.data = binary.LittleEndian.AppendUint64(a.data, uint64(*p))
		} else if b := a.take(8); b != nil {
			*p = T(binary.LittleEndian.Uint64(b))
		}
	}
}

// Flag is one or more bools.
func (a *Archive) Flag(parts ...*bool) {
	for _, p := range parts {
		var n uint8
		if *p {
			n = 1
		}
		if Number(a, &n); a.err == nil {
			*p = n != 0
		}
	}
}

// Slice is a slice, whose length is part of the state; each does an element.
func Slice[T any](a *Archive, p *[]T, each func(*T)) {
	n := len(*p)
	if Number(a, &n); a.reading {
		if n < 0 || n > len(a.data) { // an element takes a byte at least
			a.err = ErrDamaged
		}
		if a.err != nil {
			return
		}
		*p = make([]T, n)
	}
	for i := range *p {
		each(&(*p)[i])
	}
}
