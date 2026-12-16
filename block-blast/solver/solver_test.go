package solver

import (
	"testing"

	"github.com/duongbui234/game-bots/block-blast/engine"
)

func newTestSolver() *Solver {
	return New(engine.DefaultRules(), engine.NewPieceSet(engine.DefaultShapes), DefaultWeights())
}

func TestSolverPlacesAllAndIsLegal(t *testing.T) {
	sv := newTestSolver()
	h := engine.Hand{sv.Set.ByName["O3"], sv.Set.ByName["I5h"], sv.Set.ByName["L4a"]}
	st := engine.State{}
	p := sv.Solve(st, h)
	if p.Dead || len(p.Moves) != 3 {
		t.Fatalf("phải đặt đủ 3 khối, plan=%+v", p)
	}
	used := map[int]bool{}
	for _, m := range p.Moves {
		if used[m.Slot] {
			t.Fatal("dùng 1 slot 2 lần")
		}
		used[m.Slot] = true
		if st.Board&m.Mask != 0 {
			t.Fatal("đặt đè")
		}
		if h[m.Slot].MaskAt(m.Row, m.Col) != m.Mask {
			t.Fatal("mask không khớp origin")
		}
		st, _ = sv.Rules.Apply(st, m.Mask)
	}
	if st.Board != p.Final.Board {
		t.Fatal("replay không khớp Final")
	}
}

// Nếu có thể clear để giữ combo thì solver phải làm.
func TestSolverKeepsCombo(t *testing.T) {
	sv := newTestSolver()
	b, _ := engine.ParseBoard(`
####.###
........
........
........
........
........
........
........`)
	st := engine.State{Board: uint64(b), Combo: 5, MovesSinceClear: 2}
	h := engine.Hand{sv.Set.ByName["I2v"], sv.Set.ByName["O2"], sv.Set.ByName["I3h"]}
	p := sv.Solve(st, h)
	// lần đặt đầu tiên bắt buộc phải clear (window còn 1)
	s := st
	ns, res := sv.Rules.Apply(s, p.Moves[0].Mask)
	if res.Lines == 0 || ns.Combo == 0 {
		t.Fatalf("solver làm vỡ combo: %+v", p.Moves)
	}
}

// Khi chỉ có một thứ tự sống sót, solver phải tìm ra.
func TestSolverFindsOnlySurvivingOrder(t *testing.T) {
	sv := newTestSolver()
	// Hàng 0 thiếu 5 ô liền (cột 0..4); các hàng 1..7 kín, chỉ cột 0..4 của hàng 0 trống.
	b, _ := engine.ParseBoard(`
.....###
########
########
########
########
########
########
.#######`)
	st := engine.State{Board: uint64(b)}
	// I5h phải đặt trước để clear hàng 0; sau đó O2 mới có chỗ? Không: sau clear hàng 0
	// thì hàng 0 trống hoàn toàn, I2h đặt được. O2 không bao giờ vừa nếu đặt sai.
	h := engine.Hand{sv.Set.ByName["I2h"], sv.Set.ByName["I5h"], sv.Set.ByName["I3h"]}
	p := sv.Solve(st, h)
	if p.Dead {
		t.Fatalf("có đường sống nhưng solver báo chết")
	}
	if h[p.Moves[0].Slot].Name != "I5h" {
		t.Fatalf("phải đặt I5h trước, got %s", h[p.Moves[0].Slot].Name)
	}
}

func BenchmarkSolveEmpty(b *testing.B) {
	sv := newTestSolver()
	h := engine.Hand{sv.Set.ByName["I2h"], sv.Set.ByName["L3a"], sv.Set.ByName["T4a"]}
	for i := 0; i < b.N; i++ {
		sv.Solve(engine.State{}, h)
	}
}

func BenchmarkSolveMid(b *testing.B) {
	sv := newTestSolver()
	bd, _ := engine.ParseBoard(`
##..####
##...###
#.....##
........
...##...
..####..
.######.
########`)
	h := engine.Hand{sv.Set.ByName["I3h"], sv.Set.ByName["L4e"], sv.Set.ByName["O2"]}
	for i := 0; i < b.N; i++ {
		sv.Solve(engine.State{Board: uint64(bd)}, h)
	}
}

func BenchmarkSolveLookahead(b *testing.B) {
	sv := newTestSolver()
	sv.TopK, sv.Samples = 6, 8
	bd, _ := engine.ParseBoard(`
##..####
##...###
#.....##
........
...##...
..####..
.######.
########`)
	h := engine.Hand{sv.Set.ByName["I3h"], sv.Set.ByName["L4e"], sv.Set.ByName["O2"]}
	for i := 0; i < b.N; i++ {
		sv.Solve(engine.State{Board: uint64(bd)}, h)
	}
}
