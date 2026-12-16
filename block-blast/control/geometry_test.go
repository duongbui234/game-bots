package control

import (
	"math"
	"testing"
)

func TestDropFingerRoundTrip(t *testing.T) {
	c := &Calib{BoardX: 60, BoardY: 700, Cell: 131, DragOffset: Point{X: 0, Y: -260}, Steps: 10}
	f := c.DropFinger(2, 3, 2, 3)
	off := c.OffsetFromObservation(f, 2, 3, 2, 3)
	if math.Abs(off.X-c.DragOffset.X) > 1e-9 || math.Abs(off.Y-c.DragOffset.Y) > 1e-9 {
		t.Fatalf("offset %v != %v", off, c.DragOffset)
	}
	// ngón tay phải ở dưới tâm khối (offset Y âm)
	center := c.CellCenter(2, 3)
	if f.Y <= center.Y {
		t.Fatalf("ngón tay phải nằm dưới khối: f=%v center=%v", f, center)
	}
	p := c.DragPath(0, 2, 3, 2, 3)
	if len(p) != 11 || p[len(p)-1] != f {
		t.Fatal("drag path sai")
	}
}
