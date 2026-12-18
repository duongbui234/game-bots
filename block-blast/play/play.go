// Package play là vòng tự chơi: chụp màn hình -> đọc bàn + khay -> giải -> kéo
// một khối -> chờ hiệu ứng xong -> đọc lại để kiểm tra khối rơi đúng chỗ -> lặp.
//
// Mỗi lần chỉ kéo một khối rồi đọc lại màn hình và giải lại với các khối còn lại,
// nên nếu khối rơi lệch hay không rơi thì bot đi tiếp từ bàn thật chứ không chạy
// tiếp kế hoạch cũ.
//
// Không phụ thuộc điện thoại thật: chỉ cần một wda.Device (test dùng máy giả).
package play

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/duongbui234/game-bots/block-blast/control"
	"github.com/duongbui234/game-bots/block-blast/engine"
	"github.com/duongbui234/game-bots/block-blast/solver"
	"github.com/duongbui234/game-bots/block-blast/vision"
	"github.com/duongbui234/game-bots/shared/wda"
)

// Config là các thông số chỉnh được từ dòng lệnh.
type Config struct {
	DryRun bool // chỉ in nước đi, không kéo; người chơi tự đặt, bot đọc lại và gợi ý tiếp

	// DragOffset (đơn vị: số ô bàn): game vẽ khối lệch so với ngón tay một đoạn,
	// tâm khối = ngón tay + DragOffset × cỡ ô. Y âm = khối nằm phía trên ngón tay.
	DragOffset wda.Point
	AutoOffset bool // khối rơi lệch thì tự sửa DragOffset theo độ lệch thấy được
	// ProbeOffsets: khi khối không rơi xuống bàn (không biết lệch bao nhiêu), bot
	// chuyển sang dò: đặt khối vào giữa bàn, lần lượt thử độ lệch dọc = độ lệch
	// hiện tại + từng giá trị ở đây (số ô). Khối rơi được là biết độ lệch đúng.
	// Thử hết mà vẫn không rơi thì dừng (nhiều khả năng kéo không nhấc được khối).
	ProbeOffsets []float64

	Steps  int // số bước di chuyển ngón tay
	HoldMs int // giữ ngón tay ở điểm đầu/cuối
	StepMs int // thời gian mỗi bước

	Wait          time.Duration // chờ sau khi thả tay rồi mới bắt đầu chụp
	Poll          time.Duration // khoảng cách giữa 2 lần chụp khi chờ màn hình đứng yên
	StableFrames  int           // số cặp khung liền nhau giống nhau thì coi là đứng yên
	StableDiff    float64       // chênh lệch độ sáng trung bình (0-255) tối đa giữa 2 khung "giống nhau"
	SettleTimeout time.Duration // quá thời gian này thì dùng khung mới nhất dù còn chuyển động

	MaxMoves    int // số lần đặt khối tối đa (dry-run: số lần gợi ý); 0 = không giới hạn
	MaxMismatch int // số lần liên tiếp khối không rơi đúng chỗ thì dừng
	ReadRetries int // đọc ảnh lỗi / khay trống: thử lại bấy nhiêu lần rồi mới dừng

	DebugDir string // nơi lưu ảnh khi dừng bất thường; "" = không lưu
}

func DefaultConfig() Config {
	return Config{
		AutoOffset:   true,
		ProbeOffsets: []float64{0, -2, -4, 2},
		Steps:        12, HoldMs: 80, StepMs: 15,
		Wait: 400 * time.Millisecond, Poll: 250 * time.Millisecond,
		StableFrames: 1, StableDiff: 2, SettleTimeout: 4 * time.Second,
		MaxMismatch: 3, ReadRetries: 4,
		DebugDir: "debug",
	}
}

// Reason là lý do vòng chơi dừng.
type Reason string

const (
	ReasonGameOver     Reason = "game over (không còn khối nào đặt được)"
	ReasonUnrecognized Reason = "không đọc được màn hình"
	ReasonNoPieces     Reason = "khay trống quá lâu"
	ReasonMismatch     Reason = "khối không rơi đúng chỗ nhiều lần liên tiếp"
	ReasonMaxMoves     Reason = "đủ số lượt tối đa"
	ReasonCanceled     Reason = "bị dừng (Ctrl+C)"
	ReasonDeviceError  Reason = "lỗi điện thoại/WDA"
)

// Stats là kết quả một lần chạy.
type Stats struct {
	Moves      int // số khối đã kéo (dry-run: số lần gợi ý)
	Mismatches int // tổng số lần khối không rơi đúng chỗ
	Score      int // điểm bot tự tính theo luật trong engine (chưa đối chiếu với game)
	Combo      int
	MaxCombo   int
	Offset     wda.Point // DragOffset cuối cùng (số ô), sau khi tự sửa
	Reason     Reason
	Saved      string // ảnh đã lưu khi dừng, nếu có
	Err        error
}

// Loop chạy vòng chơi trên một Device.
type Loop struct {
	Dev    wda.Device
	Solver *solver.Solver
	Read   func(image.Image) (*vision.Result, error)
	Cfg    Config
	Log    io.Writer

	// Sleep cho phép test bỏ qua thời gian chờ. Mặc định: ngủ thật, dừng khi ctx huỷ.
	Sleep func(ctx context.Context, d time.Duration) error
	Now   func() time.Time
}

// New dựng Loop với vision mặc định.
func New(dev wda.Device, sv *solver.Solver, cfg Config, log io.Writer) *Loop {
	set := sv.Set
	return &Loop{
		Dev: dev, Solver: sv, Cfg: cfg, Log: log,
		Read: func(img image.Image) (*vision.Result, error) {
			return vision.Parse(img, set, vision.DefaultParams())
		},
	}
}

type observation struct {
	img image.Image
	res *vision.Result
}

// pending là lần kéo vừa làm, chờ đối chiếu với màn hình.
type pending struct {
	move engine.Move
}

func (l *Loop) logf(format string, a ...any) {
	if l.Log != nil {
		fmt.Fprintf(l.Log, format+"\n", a...)
	}
}

func (l *Loop) sleep(ctx context.Context, d time.Duration) error {
	if l.Sleep != nil {
		return l.Sleep(ctx, d)
	}
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (l *Loop) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

// Run chạy tới khi game over, đủ lượt, lỗi hoặc ctx bị huỷ.
func (l *Loop) Run(ctx context.Context) Stats {
	cfg := l.Cfg
	st := Stats{Offset: cfg.DragOffset}
	var (
		state      engine.State
		hand       engine.Hand
		last       *vision.Result // lần đọc trước (để biết vùng cần so khi chờ)
		pend       *pending
		mismatchRn int
		haveState  bool
		prevImg    image.Image // ảnh ngay trước lần kéo gần nhất
		probing    bool        // đang dò độ lệch
		probeTry   int
		probeBase  wda.Point
	)
	stop := func(r Reason, img image.Image, err error) Stats {
		st.Reason, st.Err = r, err
		st.Score, st.Combo = state.Score, state.Combo
		if img != nil {
			st.Saved = l.save(img, r)
		}
		return st
	}

	for {
		if ctx.Err() != nil {
			return stop(ReasonCanceled, nil, nil)
		}
		obs, reason, err := l.observe(ctx, last)
		if reason != "" {
			var img image.Image
			if obs != nil {
				img = obs.img
			}
			return stop(reason, img, err)
		}
		res := obs.res
		newHand := engine.Hand(res.Pieces)

		if haveState {
			changed := res.Board != state.Board || !sameHand(hand, newHand)
			if cfg.DryRun && !changed {
				// người chơi chưa đặt gì: chờ rồi chụp lại
				last = res
				if err := l.sleep(ctx, cfg.Poll); err != nil {
					return stop(ReasonCanceled, nil, nil)
				}
				continue
			}
			ns, mv, ok := reconcile(l.Solver.Rules, state, hand, res.Board)
			switch {
			case pend != nil && ok && mv.Slot == pend.move.Slot && mv.Row == pend.move.Row && mv.Col == pend.move.Col:
				mismatchRn = 0
				if probing {
					probing = false
					l.logf("  dò xong: độ lệch kéo (%.2f, %.2f) ô", st.Offset.X, st.Offset.Y)
				}
			case pend != nil:
				st.Mismatches++
				mismatchRn++
				what := "khối không được đặt (có thể rơi ra ngoài hoặc kéo không ăn)"
				if ok {
					dr, dc := mv.Row-pend.move.Row, mv.Col-pend.move.Col
					what = fmt.Sprintf("khối rơi lệch %+d hàng, %+d cột so với dự tính", dr, dc)
					if cfg.AutoOffset && mv.Slot == pend.move.Slot {
						st.Offset.X += float64(dc)
						st.Offset.Y += float64(dr)
						what += fmt.Sprintf("; sửa độ lệch kéo thành (%.2f, %.2f) ô", st.Offset.X, st.Offset.Y)
						if probing {
							// dò xong: các lần hỏng trước đó là do chưa biết độ lệch
							probing, mismatchRn = false, 0
						}
					}
				}
				l.logf("  ! lượt %d: %s", st.Moves, what)
				tag := fmt.Sprintf("mismatch-%d", st.Mismatches)
				l.save(prevImg, Reason(tag+"-before"))
				l.save(obs.img, Reason(tag+"-after"))
				if !ok && cfg.AutoOffset && len(cfg.ProbeOffsets) > 0 {
					// không biết lệch bao nhiêu: dò bằng cách đặt vào giữa bàn
					if !probing {
						probing, probeTry, probeBase = true, 0, st.Offset
					}
					if probeTry >= len(cfg.ProbeOffsets) {
						return stop(ReasonMismatch, obs.img, nil)
					}
					st.Offset = wda.Point{X: probeBase.X, Y: probeBase.Y + cfg.ProbeOffsets[probeTry]}
					probeTry++
					l.logf("  dò độ lệch: thử (%.2f, %.2f) ô, đặt khối vào giữa bàn", st.Offset.X, st.Offset.Y)
				} else if mismatchRn >= cfg.MaxMismatch && cfg.MaxMismatch > 0 {
					return stop(ReasonMismatch, obs.img, nil)
				}
			case !ok && res.Board != state.Board:
				l.logf("  ! bàn thay đổi mà không khớp nước nào; đi tiếp từ bàn đọc được, combo có thể sai")
			}
			if ok {
				state = ns
			} else {
				state.Board = res.Board
			}
			if mv.Slot >= 0 && ok && cfg.DryRun {
				l.logf("  thấy đã đặt khối #%d ở hàng %d, cột %d (combo %d)", mv.Slot+1, mv.Row, mv.Col, state.Combo)
			}
		} else {
			state.Board = res.Board
			haveState = true
		}
		pend = nil
		hand = newHand
		last = res
		if state.Combo > st.MaxCombo {
			st.MaxCombo = state.Combo
		}

		if cfg.MaxMoves > 0 && st.Moves >= cfg.MaxMoves {
			return stop(ReasonMaxMoves, nil, nil)
		}

		plan := l.Solver.Solve(state, hand)
		if len(plan.Moves) == 0 {
			return stop(ReasonGameOver, obs.img, nil)
		}
		calib := l.calib(res, st.Offset)

		if cfg.DryRun {
			st.Moves++
			l.logf("Gợi ý %d (combo %d, %d lần đặt không xoá):", st.Moves, state.Combo, state.MovesSinceClear)
			s := state
			for i, m := range plan.Moves {
				p := hand[m.Slot]
				var r engine.StepResult
				s, r = l.Solver.Rules.Apply(s, m.Mask)
				path := calib.DragPath(m.Slot, m.Row, m.Col, p.H, p.W)
				a, b := path[0], path[len(path)-1]
				l.logf("  %d) khối #%d (%s) -> hàng %d, cột %d  +%d điểm, xoá %d line | kéo (%.0f,%.0f) -> (%.0f,%.0f)",
					i+1, m.Slot+1, p.Name, m.Row, m.Col, r.Gain, r.Lines, a.X, a.Y, b.X, b.Y)
			}
			if plan.Dead {
				l.logf("  (không đặt hết được 3 khối: sắp game over)")
			}
			if err := l.sleep(ctx, cfg.Poll); err != nil {
				return stop(ReasonCanceled, nil, nil)
			}
			continue
		}

		m := plan.Moves[0]
		note := ""
		if probing {
			if pm, ok := probeMove(state.Board, hand); ok {
				m, note = pm, " (nước dò độ lệch)"
			}
		}
		p := hand[m.Slot]
		path := calib.DragPath(m.Slot, m.Row, m.Col, p.H, p.W)
		after, r := l.Solver.Rules.Apply(state, m.Mask)
		a, b := path[0], path[len(path)-1]
		l.logf("lượt %d: khối #%d (%s) -> hàng %d, cột %d  +%d điểm, xoá %d line, combo %d%s | kéo (%.0f,%.0f) -> (%.0f,%.0f) px",
			st.Moves+1, m.Slot+1, p.Name, m.Row, m.Col, r.Gain, r.Lines, after.Combo, note, a.X, a.Y, b.X, b.Y)
		prevImg = obs.img
		if ctx.Err() != nil {
			return stop(ReasonCanceled, nil, nil)
		}
		if err := l.Dev.Drag(path, cfg.HoldMs, cfg.StepMs); err != nil {
			return stop(ReasonDeviceError, obs.img, err)
		}
		st.Moves++
		pend = &pending{move: m}
		if err := l.sleep(ctx, cfg.Wait); err != nil {
			return stop(ReasonCanceled, nil, nil)
		}
	}
}

// calib dựng thông số kéo cho lần đọc res; offset tính bằng số ô bàn.
func (l *Loop) calib(res *vision.Result, offset wda.Point) control.Calib {
	return res.Calib(&control.Calib{
		DragOffset: wda.Point{X: offset.X * res.Cell, Y: offset.Y * res.Cell},
		Steps:      l.Cfg.Steps, HoldMs: l.Cfg.HoldMs, StepMs: l.Cfg.StepMs,
	})
}

// observe chụp tới khi màn hình đứng yên rồi đọc. Đọc lỗi hoặc khay trống thì
// thử lại vài lần (có thể đang có hiệu ứng/hộp thoại tạm) trước khi chịu dừng.
func (l *Loop) observe(ctx context.Context, last *vision.Result) (*observation, Reason, error) {
	var lastErr error
	var img image.Image
	tries := l.Cfg.ReadRetries
	if tries < 1 {
		tries = 1
	}
	for i := 0; i < tries; i++ {
		if i > 0 {
			if err := l.sleep(ctx, l.Cfg.Poll); err != nil {
				return nil, ReasonCanceled, nil
			}
		}
		var err error
		img, err = l.settle(ctx, last)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ReasonCanceled, nil
			}
			return nil, ReasonDeviceError, err
		}
		res, err := l.Read(img)
		if err != nil {
			lastErr = err
			continue
		}
		if engine.Hand(res.Pieces).Remaining() == 0 {
			lastErr = errNoPieces
			continue
		}
		return &observation{img: img, res: res}, "", nil
	}
	if errors.Is(lastErr, errNoPieces) {
		return &observation{img: img}, ReasonNoPieces, nil
	}
	return &observation{img: img}, ReasonUnrecognized, lastErr
}

var errNoPieces = errors.New("khay trống")

// settle chụp liên tục tới khi StableFrames cặp khung liền nhau gần như giống nhau
// (trong vùng bàn + khay nếu đã biết), hoặc hết SettleTimeout.
func (l *Loop) settle(ctx context.Context, last *vision.Result) (image.Image, error) {
	prev, err := l.Dev.Screenshot()
	if err != nil {
		return nil, err
	}
	deadline := l.now().Add(l.Cfg.SettleTimeout)
	same := 0
	need := l.Cfg.StableFrames
	if need < 1 {
		need = 1
	}
	for {
		if err := l.sleep(ctx, l.Cfg.Poll); err != nil {
			return nil, err
		}
		cur, err := l.Dev.Screenshot()
		if err != nil {
			return nil, err
		}
		if frameDiff(prev, cur, region(cur, last)) <= l.Cfg.StableDiff {
			same++
			if same >= need {
				return cur, nil
			}
		} else {
			same = 0
		}
		prev = cur
		if !l.now().Before(deadline) {
			l.logf("  (màn hình chưa đứng yên sau %v, dùng khung mới nhất)", l.Cfg.SettleTimeout)
			return cur, nil
		}
	}
}

// region là vùng bàn + khay theo lần đọc trước; chưa đọc thì cả ảnh. Bỏ qua phần
// còn lại (quảng cáo, điểm số nhảy) để không chờ mãi.
func region(img image.Image, last *vision.Result) image.Rectangle {
	b := img.Bounds()
	if last == nil {
		return b
	}
	r := last.BoardRect
	r.Max.Y += r.Dy() / 2
	return r.Intersect(b)
}

// frameDiff: chênh lệch độ sáng trung bình (0-255) trên lưới 48x48 điểm trong vùng r.
func frameDiff(a, b image.Image, r image.Rectangle) float64 {
	if a.Bounds() != b.Bounds() || r.Empty() {
		return math.Inf(1)
	}
	const n = 48
	sum := 0.0
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			x := r.Min.X + (2*j+1)*r.Dx()/(2*n)
			y := r.Min.Y + (2*i+1)*r.Dy()/(2*n)
			sum += math.Abs(lum(a, x, y) - lum(b, x, y))
		}
	}
	return sum / (n * n)
}

func lum(img image.Image, x, y int) float64 {
	r, g, b, _ := img.At(x, y).RGBA()
	return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 257
}

// probeMove chọn nước đặt khối gần giữa bàn nhất, ưu tiên khối nhỏ, để khi độ
// lệch kéo sai vài ô thì khối vẫn rơi xuống bàn và bot đo được độ lệch.
func probeMove(board uint64, h engine.Hand) (engine.Move, bool) {
	best, bestScore, found := engine.Move{}, math.Inf(1), false
	for slot, p := range h {
		if p == nil {
			continue
		}
		fit := p.FitMask(board)
		for i, o := range p.Origins {
			if fit&(1<<uint(o)) == 0 {
				continue
			}
			r, c := o/8, o%8
			cr, cc := float64(r)+float64(p.H)/2, float64(c)+float64(p.W)/2
			score := math.Abs(cr-4) + math.Abs(cc-4) + 0.5*float64(p.H+p.W)
			if score < bestScore {
				best, bestScore, found = engine.Move{Slot: slot, Row: r, Col: c, Mask: p.Placements[i]}, score, true
			}
		}
	}
	return best, found
}

// reconcile tìm nước (khối trong hand, vị trí) biến state thành bàn newBoard.
// Trả Slot = -1 nếu bàn không đổi.
func reconcile(rules engine.Rules, st engine.State, h engine.Hand, newBoard uint64) (engine.State, engine.Move, bool) {
	if newBoard == st.Board {
		return st, engine.Move{Slot: -1}, false
	}
	for slot, p := range h {
		if p == nil {
			continue
		}
		fit := p.FitMask(st.Board)
		for i, o := range p.Origins {
			if fit&(1<<uint(o)) == 0 {
				continue
			}
			ns, _ := rules.Apply(st, p.Placements[i])
			if ns.Board == newBoard {
				return ns, engine.Move{Slot: slot, Row: o / 8, Col: o % 8, Mask: p.Placements[i]}, true
			}
		}
	}
	return st, engine.Move{Slot: -1}, false
}

func sameHand(a, b engine.Hand) bool {
	for i := range a {
		if (a[i] == nil) != (b[i] == nil) {
			return false
		}
		if a[i] != nil && a[i].Mask != b[i].Mask {
			return false
		}
	}
	return true
}

// save ghi ảnh vào DebugDir, trả về đường dẫn ("" nếu không lưu được).
func (l *Loop) save(img image.Image, tag Reason) string {
	if l.Cfg.DebugDir == "" || img == nil {
		return ""
	}
	if err := os.MkdirAll(l.Cfg.DebugDir, 0o755); err != nil {
		l.logf("  không tạo được thư mục %s: %v", l.Cfg.DebugDir, err)
		return ""
	}
	name := l.now().Format("20060102-150405.000") + "-" + slug(string(tag)) + ".png"
	path := filepath.Join(l.Cfg.DebugDir, name)
	f, err := os.Create(path)
	if err != nil {
		l.logf("  không lưu được ảnh: %v", err)
		return ""
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		l.logf("  không lưu được ảnh: %v", err)
		return ""
	}
	return path
}

func slug(s string) string {
	switch Reason(s) {
	case ReasonGameOver:
		return "gameover"
	case ReasonUnrecognized:
		return "unrecognized"
	case ReasonNoPieces:
		return "no-pieces"
	case ReasonMismatch:
		return "mismatch-stop"
	case ReasonDeviceError:
		return "device-error"
	}
	out := []byte{}
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return "stop"
	}
	return string(out)
}
