package engine

import "math/rand"

// Hand là 3 khối đang chờ; nil = đã dùng.
type Hand [3]*Piece

func (h Hand) Remaining() int {
	n := 0
	for _, p := range h {
		if p != nil {
			n++
		}
	}
	return n
}

// Dealer sinh khối. Game thật không ngẫu nhiên đều (được cho là có thiên vị),
// nên đây chỉ là mô hình gần đúng.
type Dealer struct {
	Set *PieceSet
	Rng *rand.Rand
}

func NewDealer(set *PieceSet, seed int64) *Dealer {
	return &Dealer{Set: set, Rng: rand.New(rand.NewSource(seed))}
}

func (d *Dealer) Deal() Hand {
	var h Hand
	for i := range h {
		h[i] = d.Set.Sample(d.Rng.Float64())
	}
	return h
}

// Move là một lần đặt: khối thứ Slot trong hand, origin (Row, Col).
type Move struct {
	Slot     int
	Row, Col int
	Mask     uint64
}

// AnyFits: còn khối nào trong hand đặt được không.
func AnyFits(b uint64, h Hand) bool {
	for _, p := range h {
		if p != nil && p.CanFit(b) {
			return true
		}
	}
	return false
}
