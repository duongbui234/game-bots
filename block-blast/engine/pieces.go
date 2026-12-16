package engine

import (
	"fmt"
	"math/bits"
	"strings"
)

// Piece là một hình khối (đã cố định hướng xoay; game không cho xoay).
type Piece struct {
	ID     int
	Name   string
	Cells  [][2]int // (row, col) tính từ góc trên-trái bounding box
	H, W   int
	Mask   uint64 // hình đặt ở góc (0,0)
	Size   int
	Weight float64 // trọng số xuất hiện khi random (đoán, xem README)

	// Placements[i] = mask của khối khi origin đặt tại vị trí Origins[i].
	Placements []uint64
	Origins    []int // origin = row*8+col
	originMask uint64
}

// ShapeDef: hình vẽ bằng '#', các dòng cách nhau bởi '/'.
type ShapeDef struct {
	Name   string
	Art    string
	Weight float64
}

// DefaultShapes là bộ khối mặc định. Bàn 8x8 + 3 khối là chắc chắn;
// danh sách hình và trọng số dưới đây là tổng hợp từ ảnh chụp/guide công khai,
// KHÔNG có nguồn chính thức => coi là "đoán", sửa được.
var DefaultShapes = []ShapeDef{
	// thanh thẳng
	{"I2h", "##", 1}, {"I2v", "#/#", 1},
	{"I3h", "###", 1}, {"I3v", "#/#/#", 1},
	{"I4h", "####", 1}, {"I4v", "#/#/#/#", 1},
	{"I5h", "#####", 1}, {"I5v", "#/#/#/#/#", 1},
	// vuông, chữ nhật
	{"O2", "##/##", 1}, {"O3", "###/###/###", 1},
	{"R2x3", "###/###", 1}, {"R3x2", "##/##/##", 1},
	// L 3 ô
	{"L3a", "#./##", 1}, {"L3b", ".#/##", 1}, {"L3c", "##/#.", 1}, {"L3d", "##/.#", 1},
	// L/J 4 ô
	{"L4a", "#./#./##", 1}, {"L4b", ".#/.#/##", 1}, {"L4c", "##/#./#.", 1}, {"L4d", "##/.#/.#", 1},
	{"L4e", "###/#..", 1}, {"L4f", "###/..#", 1}, {"L4g", "#../###", 1}, {"L4h", "..#/###", 1},
	// L lớn 5 ô (góc 3x3)
	{"L5a", "#../#../###", 1}, {"L5b", "..#/..#/###", 1}, {"L5c", "###/#../#..", 1}, {"L5d", "###/..#/..#", 1},
	// T
	{"T4a", "###/.#.", 1}, {"T4b", ".#./###", 1}, {"T4c", "#./##/#.", 1}, {"T4d", ".#/##/.#", 1},
	// S/Z
	{"S4a", ".##/##.", 1}, {"S4b", "##./.##", 1}, {"S4c", "#./##/.#", 1}, {"S4d", ".#/##/#.", 1},
}

// ExtraShapes: các hình có thể có ở một số bản (1x1, chéo). Không bật mặc định.
var ExtraShapes = []ShapeDef{
	{"Dot", "#", 1},
	{"D2a", "#./.#", 1}, {"D2b", ".#/#.", 1},
	{"D3a", "#../.#./..#", 1}, {"D3b", "..#/.#./#..", 1},
}

// PieceSet là tập khối đã tiền xử lý.
type PieceSet struct {
	Pieces []*Piece
	ByName map[string]*Piece
	cumW   []float64
	totalW float64
}

func NewPieceSet(defs []ShapeDef) *PieceSet {
	ps := &PieceSet{ByName: map[string]*Piece{}}
	for _, d := range defs {
		p := MustParsePiece(d.Name, d.Art)
		p.ID = len(ps.Pieces)
		p.Weight = d.Weight
		ps.Pieces = append(ps.Pieces, p)
		ps.ByName[p.Name] = p
		ps.totalW += d.Weight
		ps.cumW = append(ps.cumW, ps.totalW)
	}
	return ps
}

// Sample chọn khối theo trọng số; u trong [0,1).
func (ps *PieceSet) Sample(u float64) *Piece {
	x := u * ps.totalW
	for i, c := range ps.cumW {
		if x < c {
			return ps.Pieces[i]
		}
	}
	return ps.Pieces[len(ps.Pieces)-1]
}

func (ps *PieceSet) Prob(p *Piece) float64 { return p.Weight / ps.totalW }

func MustParsePiece(name, art string) *Piece {
	p, err := ParsePiece(name, art)
	if err != nil {
		panic(err)
	}
	return p
}

func ParsePiece(name, art string) (*Piece, error) {
	rows := strings.Split(art, "/")
	p := &Piece{Name: name, H: len(rows)}
	for r, row := range rows {
		if len(row) > p.W {
			p.W = len(row)
		}
		for c, ch := range row {
			if ch == '#' {
				p.Cells = append(p.Cells, [2]int{r, c})
				p.Mask |= Bit(r, c)
			}
		}
	}
	if len(p.Cells) == 0 || p.H > N || p.W > N {
		return nil, fmt.Errorf("hình %q không hợp lệ", name)
	}
	p.Size = len(p.Cells)
	for r := 0; r+p.H <= N; r++ {
		for c := 0; c+p.W <= N; c++ {
			p.Placements = append(p.Placements, p.Mask<<(r*8+c))
			p.Origins = append(p.Origins, r*8+c)
			p.originMask |= Bit(r, c)
		}
	}
	return p, nil
}

// FitMask: tập các origin (bit) mà khối đặt vừa trên bàn b. O(số ô của khối) phép bit.
func (p *Piece) FitMask(b uint64) uint64 {
	empty := ^b
	m := p.originMask
	for _, cell := range p.Cells {
		m &= empty >> (cell[0]*8 + cell[1])
	}
	return m
}

func (p *Piece) CanFit(b uint64) bool { return p.FitMask(b) != 0 }

func (p *Piece) FitCount(b uint64) int { return bits.OnesCount64(p.FitMask(b)) }

// MaskAt trả về mask khi origin ở (r,c).
func (p *Piece) MaskAt(r, c int) uint64 { return p.Mask << (r*8 + c) }

func (p *Piece) String() string {
	var sb strings.Builder
	for r := 0; r < p.H; r++ {
		for c := 0; c < p.W; c++ {
			if p.Mask&Bit(r, c) != 0 {
				sb.WriteByte('#')
			} else {
				sb.WriteByte('.')
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}
