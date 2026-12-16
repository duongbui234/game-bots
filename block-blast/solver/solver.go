// Package solver tìm thứ tự + vị trí đặt 3 khối tối ưu.
package solver

import (
	"math"
	"math/rand"
	"sort"

	"github.com/duongbui234/game-bots/block-blast/engine"
)

type Solver struct {
	Rules engine.Rules
	Set   *engine.PieceSet
	W     Weights
	big   []*engine.Piece

	// Lookahead (expectimax rút gọn): lấy TopK trạng thái cuối tốt nhất, với mỗi
	// trạng thái bốc Samples bộ 3 khối ngẫu nhiên và giải tiếp để lấy giá trị kỳ vọng.
	TopK    int
	Samples int
	Rng     *rand.Rand

	// thống kê
	Nodes int64
}

func New(rules engine.Rules, set *engine.PieceSet, w Weights) *Solver {
	s := &Solver{Rules: rules, Set: set, W: w, Rng: rand.New(rand.NewSource(1))}
	for _, n := range []string{"O3", "I5h", "I5v"} {
		if p, ok := set.ByName[n]; ok {
			s.big = append(s.big, p)
		}
	}
	return s
}

// Plan là kết quả: các nước đi theo đúng thứ tự cần thực hiện.
type Plan struct {
	Moves []engine.Move
	Value float64
	Gain  int  // điểm game kiếm được trong lượt
	Dead  bool // không đặt được hết 3 khối => game over
	Final engine.State
}

type stateKey struct {
	b     uint64
	combo int32
	msc   int32
}

type search struct {
	s     *Solver
	cache map[stateKey]float64
	best  Plan
	path  []engine.Move
	topK  int
	top   []leaf // khi lookahead: giữ topK leaf tốt nhất, khác trạng thái
}

type leaf struct {
	key   stateKey
	value float64 // giá trị chưa lookahead
	gain  int
	final engine.State
	moves []engine.Move
}

// Solve trả về plan tốt nhất cho state hiện tại và hand.
func (sv *Solver) Solve(st engine.State, h engine.Hand) Plan {
	if sv.TopK > 0 && sv.Samples > 0 {
		return sv.solveLookahead(st, h)
	}
	p, _ := sv.solveOnce(st, h, 0)
	return p
}

func (sv *Solver) solveOnce(st engine.State, h engine.Hand, topK int) (Plan, []leaf) {
	se := &search{s: sv, cache: make(map[stateKey]float64, 4096), topK: topK}
	se.best.Value = math.Inf(-1)
	se.dfs(st, h, 0)
	sort.Slice(se.top, func(i, j int) bool { return se.top[i].value > se.top[j].value })
	return se.best, se.top
}

func (se *search) dfs(st engine.State, h engine.Hand, gain int) {
	if h.Remaining() == 0 {
		se.leaf(st, gain, false)
		return
	}
	placed := false
	var tried [3]int
	nt := 0
	for slot, p := range h {
		if p == nil {
			continue
		}
		dup := false
		for i := 0; i < nt; i++ {
			if tried[i] == p.ID {
				dup = true
			}
		}
		if dup {
			continue
		}
		tried[nt] = p.ID
		nt++
		fit := p.FitMask(st.Board)
		if fit == 0 {
			continue
		}
		for i, o := range p.Origins {
			if fit&(1<<uint(o)) == 0 {
				continue
			}
			m := p.Placements[i]
			placed = true
			se.s.Nodes++
			ns, res := se.s.Rules.Apply(st, m)
			nh := h
			nh[slot] = nil
			se.path = append(se.path, engine.Move{Slot: slot, Row: o / 8, Col: o % 8, Mask: m})
			se.dfs(ns, nh, gain+res.Gain)
			se.path = se.path[:len(se.path)-1]
		}
	}
	if !placed {
		se.leaf(st, gain, true)
	}
}

func (se *search) leaf(st engine.State, gain int, dead bool) {
	sv := se.s
	var v float64
	key := stateKey{st.Board, int32(st.Combo), int32(st.MovesSinceClear)}
	if dead {
		// vẫn ưu tiên đặt được nhiều khối nhất / nhiều điểm nhất trước khi thua
		v = sv.W.DeathPenalty + float64(len(se.path))*1000 + float64(gain)
	} else {
		ev, ok := se.cache[key]
		if !ok {
			f := ComputeFeatures(st.Board, sv.Set, sv.big)
			ev = sv.W.evalState(st, f, sv.Rules.ComboWindow)
			se.cache[key] = ev
		}
		v = sv.W.Score*float64(gain) + ev
	}
	if v > se.best.Value {
		se.best = Plan{Moves: append([]engine.Move(nil), se.path...), Value: v, Gain: gain, Dead: dead, Final: st}
	}
	if se.topK > 0 && !dead {
		se.pushTop(key, v, gain, st)
	}
}

// pushTop giữ tối đa topK leaf tốt nhất, mỗi trạng thái cuối chỉ một lần.
func (se *search) pushTop(key stateKey, v float64, gain int, st engine.State) {
	minI := -1
	for i := range se.top {
		if se.top[i].key == key {
			if se.top[i].value < v {
				se.top[i] = leaf{key, v, gain, st, append([]engine.Move(nil), se.path...)}
			}
			return
		}
		if minI < 0 || se.top[i].value < se.top[minI].value {
			minI = i
		}
	}
	l := leaf{key, v, gain, st, append([]engine.Move(nil), se.path...)}
	if len(se.top) < se.topK {
		se.top = append(se.top, l)
	} else if v > se.top[minI].value {
		se.top[minI] = l
	}
}

// solveLookahead: chọn trong TopK ứng viên theo giá trị kỳ vọng sau lượt kế tiếp.
func (sv *Solver) solveLookahead(st engine.State, h engine.Hand) Plan {
	base, cands := sv.solveOnce(st, h, sv.TopK)
	if base.Dead || len(cands) <= 1 {
		return base
	}
	// dùng cùng bộ hand mẫu cho mọi ứng viên (common random numbers) để so công bằng
	hands := make([]engine.Hand, sv.Samples)
	for i := range hands {
		for j := 0; j < 3; j++ {
			hands[i][j] = sv.Set.Sample(sv.Rng.Float64())
		}
	}
	bestV := math.Inf(-1)
	var best Plan
	for _, c := range cands {
		sum := 0.0
		for _, nh := range hands {
			p, _ := sv.solveOnce(c.final, nh, 0)
			sum += p.Value
		}
		v := sv.W.Score*float64(c.gain) + sum/float64(len(hands))
		if v > bestV {
			bestV = v
			best = Plan{Moves: c.moves, Value: v, Gain: c.gain, Final: c.final}
		}
	}
	return best
}
