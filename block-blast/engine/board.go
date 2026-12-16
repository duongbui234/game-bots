// Package engine mô phỏng luật Block Blast trên bitboard 64-bit.
//
// Bit index = row*8 + col (row 0 là hàng trên cùng, col 0 là cột trái).
package engine

import (
	"fmt"
	"math/bits"
	"strings"
)

const N = 8

// Board là bàn 8x8: bit = 1 nghĩa là ô đã có khối.
type Board uint64

var (
	RowMask [N]uint64
	ColMask [N]uint64
)

const Full = ^uint64(0)

func init() {
	for i := 0; i < N; i++ {
		RowMask[i] = uint64(0xFF) << (8 * i)
		var c uint64
		for r := 0; r < N; r++ {
			c |= 1 << (r*8 + i)
		}
		ColMask[i] = c
	}
}

func Bit(r, c int) uint64 { return 1 << (r*8 + c) }

func (b Board) Get(r, c int) bool { return uint64(b)&Bit(r, c) != 0 }

func (b Board) Count() int { return bits.OnesCount64(uint64(b)) }

// FullLines trả về mask các ô thuộc hàng/cột đầy, cùng số hàng và số cột đầy.
func FullLines(b uint64) (clear uint64, rows, cols int) {
	for i := 0; i < N; i++ {
		if b&RowMask[i] == RowMask[i] {
			clear |= RowMask[i]
			rows++
		}
		if b&ColMask[i] == ColMask[i] {
			clear |= ColMask[i]
			cols++
		}
	}
	return
}

// ParseBoard đọc bàn dạng text 8 dòng, '#'/'X'/'1' = có khối, còn lại = trống.
func ParseBoard(s string) (Board, error) {
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) != N {
		return 0, fmt.Errorf("cần %d dòng, có %d", N, len(lines))
	}
	var b uint64
	for r, l := range lines {
		l = strings.ReplaceAll(l, " ", "")
		if len(l) != N {
			return 0, fmt.Errorf("dòng %d cần %d ký tự, có %d", r, N, len(l))
		}
		for c, ch := range l {
			if ch == '#' || ch == 'X' || ch == 'x' || ch == '1' {
				b |= Bit(r, c)
			}
		}
	}
	return Board(b), nil
}

func (b Board) String() string {
	var sb strings.Builder
	for r := 0; r < N; r++ {
		for c := 0; c < N; c++ {
			if b.Get(r, c) {
				sb.WriteByte('#')
			} else {
				sb.WriteByte('.')
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}
