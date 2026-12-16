package solver

import (
	"math"
	"math/bits"

	"github.com/duongbui234/game-bots/block-blast/engine"
)

// Weights là trọng số heuristic chấm "độ tốt" của bàn sau khi đặt hết 3 khối.
type Weights struct {
	Score        float64 // nhân với điểm game kiếm được trong lượt
	Empty        float64 // mỗi ô trống
	Holes        float64 // ô trống bị cô lập (4 phía là khối/tường)
	Transitions  float64 // số biên trống<->đầy theo hàng+cột (độ "lởm chởm")
	DeadRisk     float64 // xác suất xấp xỉ lượt sau có khối không đặt được
	Mobility     float64 // tổng p(khối)*log(1+số chỗ đặt được)
	BigFit       float64 // thưởng nếu còn chỗ cho 3x3 / 1x5 / 5x1
	ComboKeep    float64 // giá trị của việc đang giữ combo, nhân với mức combo
	ComboUrgent  float64 // phạt khi combo sắp vỡ (MovesSinceClear cao) mà bàn chưa có line gần đầy
	NearLines    float64 // số hàng/cột chỉ thiếu 1-2 ô (nguồn clear cho lượt sau)
	DeathPenalty float64 // giá trị khi hết đường (game over)

	// ComboDanger: 0 = giữ chuỗi với trọng số cố định. >0 = giảm giá trị giữ chuỗi
	// khi bàn nguy hiểm: factor = 1 - ComboDanger*danger, danger trong [0,1]
	// (xem Danger()). 1 = bàn nguy hiểm tối đa thì coi chuỗi như không có giá trị.
	ComboDanger float64
}

func DefaultWeights() Weights {
	return Weights{
		Score:        1,
		Empty:        2,
		Holes:        -25,
		Transitions:  -3,
		DeadRisk:     -2000,
		Mobility:     20,
		BigFit:       30,
		ComboKeep:    15,
		ComboUrgent:  -40,
		NearLines:    6,
		DeathPenalty: -1e6,
	}
}

var (
	notCol0 = ^engine.ColMask[0]
	notCol7 = ^engine.ColMask[7]
	notRow0 = ^engine.RowMask[0]
	notRow7 = ^engine.RowMask[7]
)

// Features tách riêng để test và để in debug.
type Features struct {
	Empty, Holes, Transitions int
	DeadRisk, Mobility        float64
	BigFit                    int
	NearLines                 int
}

func ComputeFeatures(b uint64, set *engine.PieceSet, big []*engine.Piece) Features {
	var f Features
	e := ^b
	f.Empty = bits.OnesCount64(e)

	left := (e << 1) & notCol0  // tại ô c: ô c-1 trống
	right := (e >> 1) & notCol7 // tại ô c: ô c+1 trống
	up := e << 8
	down := e >> 8
	f.Holes = bits.OnesCount64(e &^ (left | right | up | down))

	h := (e ^ (e >> 1)) & notCol7
	v := (e ^ (e >> 8)) & notRow7
	f.Transitions = bits.OnesCount64(h) + bits.OnesCount64(v) +
		bits.OnesCount64(e&engine.ColMask[0]) + bits.OnesCount64(e&engine.ColMask[7]) +
		bits.OnesCount64(e&engine.RowMask[0]) + bits.OnesCount64(e&engine.RowMask[7])

	pDead := 0.0
	for _, p := range set.Pieces {
		n := p.FitCount(b)
		pr := set.Prob(p)
		if n == 0 {
			pDead += pr
		} else {
			f.Mobility += pr * math.Log(1+float64(n))
		}
	}
	// xấp xỉ: 1 trong 3 khối lượt sau không đặt được trên bàn hiện tại
	f.DeadRisk = 1 - math.Pow(1-pDead, 3)

	for _, p := range big {
		if p.CanFit(b) {
			f.BigFit++
		}
	}
	for i := 0; i < engine.N; i++ {
		if k := 8 - bits.OnesCount64(b&engine.RowMask[i]); k >= 1 && k <= 2 {
			f.NearLines++
		}
		if k := 8 - bits.OnesCount64(b&engine.ColMask[i]); k >= 1 && k <= 2 {
			f.NearLines++
		}
	}
	_ = notRow0
	return f
}

func (w *Weights) evalState(s engine.State, f Features, window int) float64 {
	v := w.Empty*float64(f.Empty) +
		w.Holes*float64(f.Holes) +
		w.Transitions*float64(f.Transitions) +
		w.DeadRisk*f.DeadRisk +
		w.Mobility*f.Mobility +
		w.BigFit*float64(f.BigFit) +
		w.NearLines*float64(f.NearLines)
	if s.Combo > 0 {
		k := 1.0
		if w.ComboDanger > 0 {
			k = 1 - w.ComboDanger*Danger(f)
			if k < 0 {
				k = 0
			}
		}
		v += k * w.ComboKeep * float64(s.Combo)
		// lượt sau còn (window - MovesSinceClear) lần đặt để giữ combo.
		left := window - s.MovesSinceClear
		if left <= 1 && f.NearLines == 0 {
			v += k * w.ComboUrgent * float64(s.Combo)
		}
	}
	return v
}

// Danger ước lượng độ nguy hiểm của bàn trong [0,1] từ:
//   - độ đầy: 24 ô đầy trở xuống = 0, 48 ô trở lên = 1
//   - số khối khó (3x3, 1x5, 5x1) không còn chỗ đặt
//   - DeadRisk: xác suất xấp xỉ bộ 3 khối sau có khối không đặt được
func Danger(f Features) float64 {
	fill := (float64(64-f.Empty) - 24) / 24
	fill = clamp01(fill)
	big := float64(3-f.BigFit) / 3
	return clamp01(0.4*fill + 0.3*big + f.DeadRisk)
}

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}
