// Package vision đọc bàn 8x8 và 3 khối đang chờ từ ảnh chụp màn hình Block Blast.
//
// Cách làm (không phụ thuộc độ phân giải):
//  1. Màu nền = màu xuất hiện nhiều nhất trong ảnh.
//  2. Bàn = dải hàng dài nhất mà phần lớn pixel khác màu nền, rồi tìm cột tương tự
//     trong dải đó => hình vuông chứa bàn (kể cả viền).
//  3. Mỗi ô: lấy trung bình màu vùng giữa ô. Ô có khối thì màu "đậm sắc" (chroma
//     cao), ô trống thì xám đục => chia 2 nhóm bằng Otsu trên chroma.
//  4. Khay: dải dưới bàn chia 3 slot. Trong mỗi slot lấy bounding box các pixel khác
//     màu nền, suy ra số hàng/cột từ cỡ ô khay (= TrayRatio × cỡ ô bàn), rồi lấy mẫu
//     tâm từng ô con.
package vision

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/duongbui234/game-bots/block-blast/control"
	"github.com/duongbui234/game-bots/block-blast/engine"
)

// Params là các ngưỡng; mặc định đo trên ảnh theme hồng.
type Params struct {
	BgDist      float64 // khoảng cách RGB tối thiểu để coi pixel khác màu nền
	RowFrac     float64 // tỉ lệ pixel khác nền để coi một hàng/cột thuộc bàn
	BoardInset  float64 // viền bàn / cạnh bàn
	TrayRatio   float64 // cỡ ô khay / cỡ ô bàn
	TrayTop     float64 // khay bắt đầu dưới đáy bàn TrayTop × cạnh bàn
	TrayBottom  float64 // và kết thúc ở TrayBottom × cạnh bàn
	MinChroma   float64 // khi bàn toàn một loại ô: chroma trên ngưỡng này là có khối
	SplitChroma float64 // chênh chroma tối thiểu giữa 2 nhóm để tin Otsu
}

func DefaultParams() Params {
	return Params{
		BgDist: 20, RowFrac: 0.6, BoardInset: 0.018, TrayRatio: 0.455,
		TrayTop: 0.04, TrayBottom: 0.5, MinChroma: 95, SplitChroma: 35,
	}
}

type Point struct{ X, Y float64 }

// Result là những gì đọc được từ một ảnh.
type Result struct {
	Board     uint64
	Pieces    [3]*engine.Piece // nil = slot trống (khối đã dùng)
	PieceArt  [3]string        // hình đọc được, dạng "#./##"
	BoardRect image.Rectangle  // kể cả viền
	GridX     float64          // góc trên-trái ô (0,0)
	GridY     float64
	Cell      float64
	Slots     [3]Point // tâm bounding box từng khối trong khay (chỗ chạm để nhấc)
	Chroma    [64]float64
}

// Parse đọc ảnh. set dùng để gán tên khối; khối lạ vẫn trả về dạng custom.
func Parse(img image.Image, set *engine.PieceSet, p Params) (*Result, error) {
	b := img.Bounds()
	bg := backgroundColor(img)
	far := func(x, y int) bool { return dist(at(img, x, y), bg) > p.BgDist }

	// 2. tìm bàn: theo hàng
	y0, y1 := longestRun(b.Min.Y, b.Max.Y, func(y int) bool {
		n, tot := 0, 0
		for x := b.Min.X; x < b.Max.X; x += 2 {
			tot++
			if far(x, y) {
				n++
			}
		}
		return float64(n) >= p.RowFrac*float64(tot)
	})
	if y1-y0 < b.Dy()/6 {
		return nil, errors.New("không tìm thấy bàn (dải hàng quá ngắn)")
	}
	x0, x1 := longestRun(b.Min.X, b.Max.X, func(x int) bool {
		n, tot := 0, 0
		for y := y0; y < y1; y += 2 {
			tot++
			if far(x, y) {
				n++
			}
		}
		return float64(n) >= p.RowFrac*float64(tot)
	})
	w, h := float64(x1-x0), float64(y1-y0)
	if w == 0 || math.Abs(w-h)/w > 0.12 {
		return nil, fmt.Errorf("vùng bàn không vuông: %vx%v", w, h)
	}
	r := &Result{BoardRect: image.Rect(x0, y0, x1, y1)}
	inset := p.BoardInset * w
	r.GridX, r.GridY = float64(x0)+inset, float64(y0)+inset
	r.Cell = (w - 2*inset) / 8

	// 3. ô bàn
	for row := 0; row < 8; row++ {
		for col := 0; col < 8; col++ {
			cx := r.GridX + (float64(col)+0.5)*r.Cell
			cy := r.GridY + (float64(row)+0.5)*r.Cell
			c := meanColor(img, cx, cy, r.Cell*0.2)
			r.Chroma[row*8+col] = chroma(c)
		}
	}
	occ := classify(r.Chroma[:], p)
	for i, o := range occ {
		if o {
			r.Board |= 1 << uint(i)
		}
	}

	// 4. khay
	ty0 := y1 + int(p.TrayTop*h)
	ty1 := y1 + int(p.TrayBottom*h)
	if ty1 > b.Max.Y {
		ty1 = b.Max.Y
	}
	trayCell := p.TrayRatio * r.Cell
	for s := 0; s < 3; s++ {
		sx0 := x0 + s*(x1-x0)/3
		sx1 := x0 + (s+1)*(x1-x0)/3
		art, center, ok := readSlot(img, far, sx0, sx1, ty0, ty1, trayCell)
		if !ok {
			continue
		}
		r.PieceArt[s] = art
		r.Slots[s] = center
		r.Pieces[s] = matchPiece(set, art, s)
	}
	return r, nil
}

func readSlot(img image.Image, far func(x, y int) bool, x0, x1, y0, y1 int, cell float64) (string, Point, bool) {
	// bounding box: chỉ tính hàng/cột có >= 3 pixel khác nền (bỏ nhiễu)
	minCount := 3
	bx0, bx1, by0, by1 := -1, -1, -1, -1
	for y := y0; y < y1; y++ {
		n := 0
		for x := x0; x < x1; x++ {
			if far(x, y) {
				n++
			}
		}
		if n >= minCount {
			if by0 < 0 {
				by0 = y
			}
			by1 = y + 1
		}
	}
	for x := x0; x < x1; x++ {
		n := 0
		for y := y0; y < y1; y++ {
			if far(x, y) {
				n++
			}
		}
		if n >= minCount {
			if bx0 < 0 {
				bx0 = x
			}
			bx1 = x + 1
		}
	}
	if bx0 < 0 || by0 < 0 {
		return "", Point{}, false
	}
	bw, bh := float64(bx1-bx0), float64(by1-by0)
	cols := int(math.Round(bw / cell))
	rows := int(math.Round(bh / cell))
	if cols < 1 || rows < 1 || cols > 5 || rows > 5 {
		return "", Point{}, false
	}
	cw, ch := bw/float64(cols), bh/float64(rows)
	var sb strings.Builder
	any := false
	for r := 0; r < rows; r++ {
		if r > 0 {
			sb.WriteByte('/')
		}
		for c := 0; c < cols; c++ {
			cx := float64(bx0) + (float64(c)+0.5)*cw
			cy := float64(by0) + (float64(r)+0.5)*ch
			if fracFar(far, cx, cy, math.Min(cw, ch)*0.25) > 0.5 {
				sb.WriteByte('#')
				any = true
			} else {
				sb.WriteByte('.')
			}
		}
	}
	if !any {
		return "", Point{}, false
	}
	return sb.String(), Point{float64(bx0) + bw/2, float64(by0) + bh/2}, true
}

func matchPiece(set *engine.PieceSet, art string, slot int) *engine.Piece {
	p, err := engine.ParsePiece(fmt.Sprintf("custom%d", slot), art)
	if err != nil {
		return nil
	}
	if set != nil {
		for _, q := range set.Pieces {
			if q.Mask == p.Mask {
				return q
			}
		}
	}
	p.ID = 1000 + slot
	return p
}

// classify chia 64 ô thành có khối / trống theo chroma.
func classify(ch []float64, p Params) []bool {
	t, lo, hi := otsu(ch)
	out := make([]bool, len(ch))
	if hi-lo < p.SplitChroma {
		// gần như cùng một loại: quyết bằng ngưỡng tuyệt đối
		all := (lo+hi)/2 > p.MinChroma
		for i := range out {
			out[i] = all
		}
		return out
	}
	for i, v := range ch {
		out[i] = v > t
	}
	return out
}

// otsu trả ngưỡng tách tốt nhất và trung bình 2 nhóm.
func otsu(v []float64) (thr, meanLo, meanHi float64) {
	best := -1.0
	for _, t := range v {
		var n0, n1 int
		var s0, s1 float64
		for _, x := range v {
			if x <= t {
				n0++
				s0 += x
			} else {
				n1++
				s1 += x
			}
		}
		if n0 == 0 || n1 == 0 {
			continue
		}
		m0, m1 := s0/float64(n0), s1/float64(n1)
		between := float64(n0) * float64(n1) * (m0 - m1) * (m0 - m1)
		if between > best {
			best, thr, meanLo, meanHi = between, t, m0, m1
		}
	}
	if best < 0 { // tất cả bằng nhau
		return v[0], v[0], v[0]
	}
	return
}

type rgb struct{ r, g, b float64 }

func at(img image.Image, x, y int) rgb {
	c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
	return rgb{float64(c.R), float64(c.G), float64(c.B)}
}

func dist(a, b rgb) float64 {
	dr, dg, db := a.r-b.r, a.g-b.g, a.b-b.b
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

func chroma(c rgb) float64 {
	return math.Max(c.r, math.Max(c.g, c.b)) - math.Min(c.r, math.Min(c.g, c.b))
}

func meanColor(img image.Image, cx, cy, rad float64) rgb {
	var s rgb
	n := 0.0
	for y := int(cy - rad); y <= int(cy+rad); y++ {
		for x := int(cx - rad); x <= int(cx+rad); x++ {
			c := at(img, x, y)
			s.r += c.r
			s.g += c.g
			s.b += c.b
			n++
		}
	}
	return rgb{s.r / n, s.g / n, s.b / n}
}

func fracFar(far func(x, y int) bool, cx, cy, rad float64) float64 {
	n, tot := 0, 0
	for y := int(cy - rad); y <= int(cy+rad); y++ {
		for x := int(cx - rad); x <= int(cx+rad); x++ {
			tot++
			if far(x, y) {
				n++
			}
		}
	}
	return float64(n) / float64(tot)
}

// backgroundColor: màu (lượng tử 5 bit/kênh) xuất hiện nhiều nhất, lấy trung bình thật.
func backgroundColor(img image.Image) rgb {
	b := img.Bounds()
	type acc struct {
		n       int
		r, g, b float64
	}
	hist := map[uint32]*acc{}
	for y := b.Min.Y; y < b.Max.Y; y += 3 {
		for x := b.Min.X; x < b.Max.X; x += 3 {
			c := at(img, x, y)
			k := uint32(c.r)>>3<<10 | uint32(c.g)>>3<<5 | uint32(c.b)>>3
			a := hist[k]
			if a == nil {
				a = &acc{}
				hist[k] = a
			}
			a.n++
			a.r += c.r
			a.g += c.g
			a.b += c.b
		}
	}
	var best *acc
	for _, a := range hist {
		if best == nil || a.n > best.n {
			best = a
		}
	}
	n := float64(best.n)
	return rgb{best.r / n, best.g / n, best.b / n}
}

// longestRun tìm đoạn dài nhất mà ok(i) đúng, cho phép hở tối đa maxGap phần tử
// (viền sáng của khối có màu gần màu nền nên đôi khi một cột/hàng lẻ bị hụt).
func longestRun(lo, hi int, ok func(int) bool) (int, int) {
	maxGap := 2 + (hi-lo)/100
	bs, be := 0, 0
	s, last := -1, -1
	for i := lo; i < hi; i++ {
		if !ok(i) {
			continue
		}
		if s >= 0 && i-last-1 > maxGap {
			if last+1-s > be-bs {
				bs, be = s, last+1
			}
			s = -1
		}
		if s < 0 {
			s = i
		}
		last = i
	}
	if s >= 0 && last+1-s > be-bs {
		bs, be = s, last+1
	}
	return bs, be
}

// Calib dựng thông số kéo thả từ kết quả đọc ảnh. DragOffset chưa biết (phải đo
// bằng một lần kéo thử), nên giữ giá trị của prev nếu có.
func (r *Result) Calib(prev *control.Calib) control.Calib {
	c := control.Calib{BoardX: r.GridX, BoardY: r.GridY, Cell: r.Cell, Steps: 12, HoldMs: 80, StepMs: 15}
	if prev != nil {
		c.DragOffset, c.Steps, c.HoldMs, c.StepMs = prev.DragOffset, prev.Steps, prev.HoldMs, prev.StepMs
		c.Slots = prev.Slots
	}
	for i, s := range r.Slots {
		if r.Pieces[i] != nil {
			c.Slots[i] = control.Point{X: s.X, Y: s.Y}
		}
	}
	return c
}
