package engine

import (
	"math/bits"
	"testing"
)

func TestPiecesValid(t *testing.T) {
	set := NewPieceSet(append(append([]ShapeDef{}, DefaultShapes...), ExtraShapes...))
	seen := map[uint64]string{}
	for _, p := range set.Pieces {
		if bits.OnesCount64(p.Mask) != p.Size {
			t.Errorf("%s size mismatch", p.Name)
		}
		if prev, ok := seen[p.Mask]; ok {
			t.Errorf("%s trùng hình với %s", p.Name, prev)
		}
		seen[p.Mask] = p.Name
		want := (N - p.H + 1) * (N - p.W + 1)
		if len(p.Placements) != want {
			t.Errorf("%s: %d placements, want %d", p.Name, len(p.Placements), want)
		}
		if p.FitCount(0) != want {
			t.Errorf("%s: FitCount(empty)=%d want %d", p.Name, p.FitCount(0), want)
		}
	}
}

// FitMask bằng bit trick phải khớp với cách kiểm tra từng placement.
func TestFitMaskMatchesBruteForce(t *testing.T) {
	set := NewPieceSet(DefaultShapes)
	x := uint64(0x9E3779B97F4A7C15)
	for iter := 0; iter < 2000; iter++ {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		b := x & (x >> 3) // ~40% đầy
		for _, p := range set.Pieces {
			fm := p.FitMask(b)
			for i, o := range p.Origins {
				ok := p.Placements[i]&b == 0
				if ok != (fm&(1<<uint(o)) != 0) {
					t.Fatalf("%s origin %d mismatch on\n%s", p.Name, o, Board(b))
				}
			}
			if fm&^p.originMask != 0 {
				t.Fatalf("%s: fit mask ngoài vùng origin", p.Name)
			}
		}
	}
}

func TestClearRowAndColumn(t *testing.T) {
	b, _ := ParseBoard(`
#######.
.......#
.......#
.......#
.......#
.......#
.......#
.......#`)
	r := DefaultRules()
	st := State{Board: uint64(b)}
	ns, res := r.Apply(st, Bit(0, 7)) // lấp góc => xoá hàng 0 và cột 7
	if res.Lines != 2 {
		t.Fatalf("lines=%d want 2", res.Lines)
	}
	if ns.Board != 0 {
		t.Fatalf("board phải trống:\n%s", Board(ns.Board))
	}
	// 1 ô + clear 2 line (combo 0): 10*(0+3)=30, + all clear
	if res.Gain != 1+30+r.AllClearBonus {
		t.Fatalf("gain=%d", res.Gain)
	}
	if ns.Combo != 2 || ns.MovesSinceClear != 0 {
		t.Fatalf("combo=%d msc=%d", ns.Combo, ns.MovesSinceClear)
	}
}

func TestComboWindow(t *testing.T) {
	r := DefaultRules() // window 3
	st := State{Combo: 4}
	for i := 1; i <= 2; i++ {
		var res StepResult
		st, res = r.Apply(st, Bit(7, i))
		if st.Combo != 4 || res.Broken {
			t.Fatalf("combo không được vỡ ở lần đặt thứ %d", i)
		}
	}
	st, res := r.Apply(st, Bit(7, 5))
	if st.Combo != 0 || !res.Broken {
		t.Fatalf("lần đặt không clear thứ 3 phải làm vỡ combo")
	}
}

func TestClearPointsFormula(t *testing.T) {
	r := DefaultRules()
	cases := []struct{ l, c, want int }{{1, 0, 10}, {2, 0, 30}, {3, 0, 60}, {4, 0, 100}, {5, 0, 150}, {2, 3, 90}}
	for _, cs := range cases {
		if got := r.ClearPoints(cs.l, cs.c); got != cs.want {
			t.Errorf("ClearPoints(%d,%d)=%d want %d", cs.l, cs.c, got, cs.want)
		}
	}
}
