package port

import (
	"testing"

	"pinballillusions/internal/x86"
)

// TestPickOne takes more scripts from a list than it has, all of them for one
// time only, as on The Vikings.
func TestPickOne(t *testing.T) {
	const vars, list, ring, scripts = 0x20000, 0x30000, 0x31000, 0x32000
	c := x86.New(0x40000)
	g := &Game{c: c, mem: c.Mem}
	g.p32(regVars, vars)
	g.p32(vars+showList, ring)
	for i := range uint32(8) {
		g.p8(list+8*i, 1)
		g.p16(list+8*i+2, uint16(0x20*(i+1)))
		g.p32(list+8*i+4, scripts+i)
	}
	for round := range uint32(3) {
		seen := map[uint32]bool{}
		for i := range uint32(8) {
			g.p16(randomNumber, uint16(37*i))
			g.pickOne(list)
			seen[g.d32(ring+4*(8*round+i))] = true
		}
		if len(seen) != 8 {
			t.Fatalf("round %d: %d different scripts, want 8", round, len(seen))
		}
	}
}
