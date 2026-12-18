package play

import (
	"image"
	"image/color"
	"math"
	"math/rand"

	"github.com/duongbui234/game-bots/block-blast/engine"
	"github.com/duongbui234/game-bots/shared/wda"
)

// fakePhone là "điện thoại" giả: giữ trạng thái game, vẽ ảnh chụp giống bố cục
// Block Blast (nền hồng, bàn tối, khay 3 khối thu nhỏ bên dưới) và xử lý kéo thả
// như game: nhấc khối ở slot gần điểm đầu, thả ở ngón tay + độ lệch thật.
type fakePhone struct {
	rules engine.Rules
	set   *engine.PieceSet
	rng   *rand.Rand
	state engine.State
	hand  engine.Hand
	// hands định sẵn (dùng trước khi bốc ngẫu nhiên)
	queue []engine.Hand

	trueOffset wda.Point // pixel: tâm khối = ngón tay + trueOffset
	flashes    int       // sau mỗi lần xoá line, số khung "hiệu ứng" trước khi đứng yên
	flashLeft  int
	flashMask  uint64
	blank      bool // màn hình lạ (vd hộp thoại game over)
	gameOverUI bool // khi không còn nước thì vẽ màn hình game over

	drags      int
	shots      int
	dragErr    error
	failDrags  int // số lần kéo đầu tiên bị "trượt" (khối không nhấc lên)
	placements int
}

// bố cục (pixel)
const (
	fW, fH   = 600, 1300
	fBoardX  = 30
	fBoardY  = 300
	fBoardSz = 540
)

var (
	fBg     = color.RGBA{236, 120, 170, 255}
	fBase   = color.RGBA{58, 40, 92, 255}
	fEmpty  = color.RGBA{76, 70, 88, 255}
	fFilled = color.RGBA{250, 196, 40, 255}
	fFlash  = color.RGBA{255, 255, 255, 255}
)

func fInset() float64 { return 0.018 * fBoardSz }
func fCell() float64  { return (fBoardSz - 2*fInset()) / 8 }
func fGrid() (float64, float64) {
	return fBoardX + fInset(), fBoardY + fInset()
}
func fTrayCell() float64 { return 0.455 * fCell() }
func fSlotCenter(s int) wda.Point {
	return wda.Point{X: fBoardX + (float64(s)+0.5)*fBoardSz/3, Y: fBoardY + fBoardSz + 0.27*fBoardSz}
}

func newFakePhone(seed int64) *fakePhone {
	set := engine.NewPieceSet(engine.DefaultShapes)
	f := &fakePhone{rules: engine.DefaultRules(), set: set, rng: rand.New(rand.NewSource(seed)), flashes: 2}
	f.deal()
	return f
}

func (f *fakePhone) deal() {
	if len(f.queue) > 0 {
		f.hand, f.queue = f.queue[0], f.queue[1:]
		return
	}
	for i := range f.hand {
		f.hand[i] = f.set.Sample(f.rng.Float64())
	}
}

func (f *fakePhone) Screenshot() (image.Image, error) {
	f.shots++
	img := image.NewRGBA(image.Rect(0, 0, fW, fH))
	fill(img, img.Bounds(), fBg)
	if f.blank || (f.gameOverUI && !engine.AnyFits(f.state.Board, f.hand)) {
		fill(img, image.Rect(150, 500, 450, 700), fBase) // hộp thoại "game over"
		return img, nil
	}
	fill(img, image.Rect(fBoardX, fBoardY, fBoardX+fBoardSz, fBoardY+fBoardSz), fBase)
	gx, gy := fGrid()
	c := fCell()
	for r := 0; r < 8; r++ {
		for col := 0; col < 8; col++ {
			bit := uint64(1) << uint(r*8+col)
			clr := fEmpty
			switch {
			case f.flashLeft > 0 && f.flashMask&bit != 0:
				clr = fFlash
				if f.flashLeft%2 == 0 {
					clr = fFilled
				}
			case f.state.Board&bit != 0:
				clr = fFilled
			}
			x0, y0 := gx+float64(col)*c, gy+float64(r)*c
			fill(img, rectF(x0+2, y0+2, x0+c-2, y0+c-2), clr)
		}
	}
	if f.flashLeft > 0 {
		f.flashLeft--
	}
	tc := fTrayCell()
	for s, p := range f.hand {
		if p == nil {
			continue
		}
		ctr := fSlotCenter(s)
		x0 := ctr.X - float64(p.W)*tc/2
		y0 := ctr.Y - float64(p.H)*tc/2
		for _, cell := range p.Cells {
			cx, cy := x0+float64(cell[1])*tc, y0+float64(cell[0])*tc
			fill(img, rectF(cx, cy, cx+tc-1, cy+tc-1), fFilled)
		}
	}
	return img, nil
}

func (f *fakePhone) Drag(path []wda.Point, holdMs, stepMs int) error {
	f.drags++
	if f.dragErr != nil {
		return f.dragErr
	}
	if f.failDrags > 0 {
		f.failDrags--
		return nil
	}
	start, end := path[0], path[len(path)-1]
	slot, best := -1, math.Inf(1)
	for s := range f.hand {
		ctr := fSlotCenter(s)
		d := math.Hypot(ctr.X-start.X, ctr.Y-start.Y)
		if f.hand[s] != nil && d < best && d < fBoardSz/6 {
			slot, best = s, d
		}
	}
	if slot < 0 {
		return nil
	}
	p := f.hand[slot]
	gx, gy := fGrid()
	c := fCell()
	cx, cy := end.X+f.trueOffset.X, end.Y+f.trueOffset.Y
	col := int(math.Round((cx-gx)/c - float64(p.W)/2))
	row := int(math.Round((cy-gy)/c - float64(p.H)/2))
	if row < 0 || col < 0 || row+p.H > 8 || col+p.W > 8 {
		return nil // thả ra ngoài: khối về khay
	}
	m := p.MaskAt(row, col)
	if m&f.state.Board != 0 {
		return nil // chồng lên ô đã có: khối về khay
	}
	before := f.state.Board | m
	var res engine.StepResult
	f.state, res = f.rules.Apply(f.state, m)
	f.placements++
	if res.Lines > 0 {
		f.flashLeft = f.flashes
		f.flashMask = before &^ f.state.Board
	}
	f.hand[slot] = nil
	if f.hand.Remaining() == 0 {
		f.deal()
	}
	return nil
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func rectF(x0, y0, x1, y1 float64) image.Rectangle {
	return image.Rect(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x1)), int(math.Round(y1)))
}
