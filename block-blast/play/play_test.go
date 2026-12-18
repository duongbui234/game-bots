package play

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/duongbui234/game-bots/block-blast/engine"
	"github.com/duongbui234/game-bots/block-blast/solver"
	"github.com/duongbui234/game-bots/shared/wda"
)

func newTestLoop(t *testing.T, dev wda.Device, mut func(*Config)) (*Loop, *bytes.Buffer) {
	t.Helper()
	set := engine.NewPieceSet(engine.DefaultShapes)
	sv := solver.New(engine.DefaultRules(), set, solver.DefaultWeights())
	cfg := DefaultConfig()
	cfg.DebugDir = t.TempDir()
	cfg.SettleTimeout = time.Hour // đồng hồ giả bên dưới không chạy, chỉ khung hình quyết định
	if mut != nil {
		mut(&cfg)
	}
	var log bytes.Buffer
	l := New(dev, sv, cfg, &log)
	l.Sleep = func(ctx context.Context, d time.Duration) error { return ctx.Err() }
	clock := time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)
	l.Now = func() time.Time { clock = clock.Add(time.Millisecond); return clock }
	return l, &log
}

// Kéo đúng độ lệch: bot phải chơi đủ số lượt, mọi khối rơi đúng chỗ, và trạng
// thái (bàn, combo, điểm) bot tự theo dõi khớp với game.
func TestLoopPlaysMatchingGame(t *testing.T) {
	f := newFakePhone(7)
	f.trueOffset = wda.Point{X: 0, Y: -1.5 * fCell()}
	l, log := newTestLoop(t, f, func(c *Config) {
		c.DragOffset = wda.Point{X: 0, Y: -1.5}
		c.MaxMoves = 24
	})
	st := l.Run(context.Background())
	if st.Reason != ReasonMaxMoves || st.Moves != 24 {
		t.Fatalf("dừng vì %q sau %d lượt, lỗi %v\n%s", st.Reason, st.Moves, st.Err, log)
	}
	if st.Mismatches != 0 || f.placements != 24 {
		t.Fatalf("mismatch %d, game đặt %d khối\n%s", st.Mismatches, f.placements, log)
	}
	if st.Score != f.state.Score || st.Combo != f.state.Combo {
		t.Fatalf("bot tính điểm %d combo %d, game %d combo %d", st.Score, st.Combo, f.state.Score, f.state.Combo)
	}
	if f.flashMask == 0 {
		t.Fatalf("24 lượt mà không xoá line nào: test không kiểm được phần chờ hiệu ứng")
	}
}

// Độ lệch cấu hình sai 1 ô theo chiều dọc: khối rơi lệch, bot phải nhận ra,
// tự sửa độ lệch rồi chơi tiếp bình thường.
func TestLoopAutoCorrectsOffset(t *testing.T) {
	f := newFakePhone(3)
	f.trueOffset = wda.Point{X: 0, Y: -2 * fCell()}
	l, log := newTestLoop(t, f, func(c *Config) {
		c.DragOffset = wda.Point{X: 0, Y: -1}
		c.MaxMoves = 15
	})
	st := l.Run(context.Background())
	if st.Reason != ReasonMaxMoves {
		t.Fatalf("dừng vì %q, lỗi %v\n%s", st.Reason, st.Err, log)
	}
	if st.Offset != (wda.Point{X: 0, Y: -2}) {
		t.Fatalf("độ lệch sau khi sửa = %+v, muốn (0,-2)\n%s", st.Offset, log)
	}
	if st.Mismatches == 0 || st.Mismatches > 3 {
		t.Fatalf("mismatch = %d\n%s", st.Mismatches, log)
	}
	if !strings.Contains(log.String(), "sửa độ lệch") {
		t.Fatalf("log không báo sửa độ lệch:\n%s", log)
	}
}

// Kéo không ăn (khối không nhấc lên): dò hết các độ lệch rồi dừng, lưu ảnh
// trước/sau mỗi lần kéo hỏng.
func TestLoopStopsWhenDragNeverPicksUp(t *testing.T) {
	f := newFakePhone(1)
	f.failDrags = 100
	l, log := newTestLoop(t, f, nil)
	st := l.Run(context.Background())
	want := 1 + len(l.Cfg.ProbeOffsets)
	if st.Reason != ReasonMismatch || st.Moves != want || f.placements != 0 {
		t.Fatalf("dừng vì %q sau %d lượt (muốn %d)\n%s", st.Reason, st.Moves, want, log)
	}
	mustExist(t, st.Saved)
	files, _ := os.ReadDir(l.Cfg.DebugDir)
	before := 0
	for _, f := range files {
		if strings.Contains(f.Name(), "before") {
			before++
		}
	}
	if before != want {
		t.Fatalf("lưu %d ảnh trước khi kéo, muốn %d", before, want)
	}
}

// Không có -auto-offset: kéo hỏng MaxMismatch lần liên tiếp thì dừng.
func TestLoopStopsOnRepeatedMismatchWithoutProbe(t *testing.T) {
	f := newFakePhone(1)
	f.failDrags = 100
	l, log := newTestLoop(t, f, func(c *Config) { c.AutoOffset = false; c.MaxMismatch = 3 })
	st := l.Run(context.Background())
	if st.Reason != ReasonMismatch || st.Moves != 3 {
		t.Fatalf("dừng vì %q sau %d lượt\n%s", st.Reason, st.Moves, log)
	}
}

// Game vẽ khối cao hơn ngón tay 3 ô, bot tưởng 0: khối nhắm sát mép trên rơi ra
// ngoài bàn. Bot phải dò bằng cách đặt vào giữa bàn, tìm ra độ lệch rồi chơi tiếp.
func TestLoopProbesUnknownOffset(t *testing.T) {
	f := newFakePhone(1)
	f.trueOffset = wda.Point{X: 0, Y: -3 * fCell()}
	// bot sẽ muốn đặt O3 sát mép trên (rơi ra ngoài)
	b, _ := engine.ParseBoard(`
........
........
........
........
######..
........
........
........`)
	f.state.Board = uint64(b)
	f.hand = engine.Hand{f.set.ByName["O3"], f.set.ByName["O3"], f.set.ByName["I5v"]}
	l, log := newTestLoop(t, f, func(c *Config) { c.MaxMoves = 12 })
	st := l.Run(context.Background())
	if st.Reason != ReasonMaxMoves {
		t.Fatalf("dừng vì %q\n%s", st.Reason, log)
	}
	if st.Offset != (wda.Point{X: 0, Y: -3}) {
		t.Fatalf("độ lệch = %+v, muốn (0,-3)\n%s", st.Offset, log)
	}
	if !strings.Contains(log.String(), "dò") {
		t.Fatalf("không dò độ lệch:\n%s", log)
	}
}

// Khay có khối nhưng không khối nào vừa: game over, lưu ảnh.
func TestLoopStopsOnGameOver(t *testing.T) {
	f := newFakePhone(1)
	full, _ := engine.ParseBoard(`
###.####
####.###
#.######
######.#
###.####
#####.##
.#######
#######.`)
	f.state.Board = uint64(full)
	f.hand = engine.Hand{f.set.ByName["O3"], f.set.ByName["I5h"], f.set.ByName["O2"]}
	l, log := newTestLoop(t, f, nil)
	st := l.Run(context.Background())
	if st.Reason != ReasonGameOver || f.drags != 0 {
		t.Fatalf("dừng vì %q, kéo %d lần\n%s", st.Reason, f.drags, log)
	}
	mustExist(t, st.Saved)
}

// Màn hình lạ (hộp thoại, quảng cáo...): thử lại vài lần rồi dừng, lưu ảnh.
func TestLoopStopsOnUnrecognizedScreen(t *testing.T) {
	f := newFakePhone(1)
	f.blank = true
	l, log := newTestLoop(t, f, nil)
	st := l.Run(context.Background())
	if st.Reason != ReasonUnrecognized || st.Err == nil || f.drags != 0 {
		t.Fatalf("dừng vì %q (%v)\n%s", st.Reason, st.Err, log)
	}
	mustExist(t, st.Saved)
}

// Chơi tới khi hết nước: game hiện màn hình game over (không đọc được) => dừng.
func TestLoopRunsUntilGameOverScreen(t *testing.T) {
	f := newFakePhone(11)
	f.gameOverUI = true
	f.state.Board, _ = func() (uint64, error) {
		b, err := engine.ParseBoard(`
##.##.##
#.##.##.
.##.##.#
##.##.##
#.##.##.
.##.##.#
##.##.##
#.##.##.`)
		return uint64(b), err
	}()
	l, log := newTestLoop(t, f, func(c *Config) { c.MaxMoves = 500 })
	st := l.Run(context.Background())
	if st.Reason != ReasonUnrecognized && st.Reason != ReasonGameOver {
		t.Fatalf("dừng vì %q sau %d lượt\n%s", st.Reason, st.Moves, log)
	}
	if st.Moves != f.placements || st.Mismatches != 0 {
		t.Fatalf("lượt %d, game đặt %d, mismatch %d\n%s", st.Moves, f.placements, st.Mismatches, log)
	}
	mustExist(t, st.Saved)
}

// Dry-run: không kéo; người chơi tự đặt, bot nhận ra nước vừa đặt và gợi ý tiếp.
func TestDryRunSuggestsWithoutDragging(t *testing.T) {
	f := newFakePhone(5)
	l, log := newTestLoop(t, f, func(c *Config) { c.DryRun = true; c.MaxMoves = 3 })
	// "người chơi" đặt khối theo gợi ý giữa các lần chụp: dùng chính bot để giải
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	polls := 0
	l.Sleep = func(ctx context.Context, d time.Duration) error {
		polls++
		if polls%4 == 0 { // thỉnh thoảng người chơi đặt một khối
			p := l.Solver.Solve(f.state, f.hand)
			if len(p.Moves) > 0 {
				m := p.Moves[0]
				pc := f.hand[m.Slot]
				gx, gy := fGrid()
				c := fCell()
				finger := wda.Point{X: gx + (float64(m.Col)+float64(pc.W)/2)*c, Y: gy + (float64(m.Row)+float64(pc.H)/2)*c}
				drags := f.drags
				f.Drag([]wda.Point{fSlotCenter(m.Slot), finger}, 0, 0)
				f.drags = drags // không tính là bot kéo
			}
		}
		return ctx.Err()
	}
	st := l.Run(ctx)
	if f.drags != 0 {
		t.Fatalf("dry-run đã kéo %d lần", f.drags)
	}
	if st.Reason != ReasonMaxMoves || st.Moves != 3 {
		t.Fatalf("dừng vì %q sau %d gợi ý\n%s", st.Reason, st.Moves, log)
	}
	if !strings.Contains(log.String(), "thấy đã đặt khối") {
		t.Fatalf("dry-run không nhận ra nước người chơi vừa đặt:\n%s", log)
	}
}

// Ctrl+C (ctx huỷ) giữa chừng: dừng sạch, không lỗi.
func TestLoopCancel(t *testing.T) {
	f := newFakePhone(2)
	l, log := newTestLoop(t, f, nil)
	ctx, cancel := context.WithCancel(context.Background())
	l.Sleep = func(c context.Context, d time.Duration) error {
		if f.drags >= 2 {
			cancel()
		}
		return c.Err()
	}
	st := l.Run(ctx)
	if st.Reason != ReasonCanceled || st.Err != nil || f.drags != 2 {
		t.Fatalf("dừng vì %q (%v), kéo %d\n%s", st.Reason, st.Err, f.drags, log)
	}
}

func TestLoopDeviceError(t *testing.T) {
	f := newFakePhone(2)
	f.dragErr = errors.New("wda: connection refused")
	l, _ := newTestLoop(t, f, nil)
	st := l.Run(context.Background())
	if st.Reason != ReasonDeviceError || st.Err == nil {
		t.Fatalf("dừng vì %q (%v)", st.Reason, st.Err)
	}
}

func TestReconcile(t *testing.T) {
	set := engine.NewPieceSet(engine.DefaultShapes)
	rules := engine.DefaultRules()
	b, _ := engine.ParseBoard(`
........
........
........
........
........
........
........
###.####`)
	st := engine.State{Board: uint64(b)}
	h := engine.Hand{set.ByName["O2"], set.ByName["I3v"], nil}
	want, _ := rules.Apply(st, set.ByName["I3v"].MaskAt(5, 3))
	ns, mv, ok := reconcile(rules, st, h, want.Board)
	if !ok || mv.Slot != 1 || mv.Row != 5 || mv.Col != 3 || ns.Combo != want.Combo || ns.Score != want.Score {
		t.Fatalf("reconcile = %+v %+v %v", mv, ns, ok)
	}
	if _, mv, ok := reconcile(rules, st, h, st.Board); ok || mv.Slot != -1 {
		t.Fatalf("bàn không đổi mà vẫn tìm ra nước")
	}
}

func mustExist(t *testing.T, path string) {
	t.Helper()
	if path == "" {
		t.Fatal("không lưu ảnh")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
