// play: bot tự chơi Block Blast trên iPhone qua WebDriverAgent.
//
// Chạy thử trước (chỉ gợi ý, không kéo):
//
//	go run ./block-blast/cmd/play -dry-run
//
// Chạy thật vài lượt để xem kéo thả có trúng không:
//
//	go run ./block-blast/cmd/play -max-moves 3
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/duongbui234/game-bots/block-blast/engine"
	"github.com/duongbui234/game-bots/block-blast/play"
	"github.com/duongbui234/game-bots/block-blast/solver"
	"github.com/duongbui234/game-bots/shared/wda"
)

// saved là phần thông số kéo thả lưu lại giữa các lần chạy.
type saved struct {
	OffsetX, OffsetY float64 // số ô
	DragMode         string
	Steps            int
	HoldMs, StepMs   int
}

func main() {
	def := play.DefaultConfig()
	url := flag.String("wda", "http://localhost:8100", "địa chỉ WebDriverAgent")
	dry := flag.Bool("dry-run", false, "chỉ in nước đi, không kéo; bạn tự đặt khối, bot đọc lại và gợi ý tiếp")
	ox := flag.Float64("offset-x", 0, "độ lệch kéo theo chiều ngang, tính bằng số ô bàn (tâm khối = ngón tay + độ lệch)")
	oy := flag.Float64("offset-y", 0, "độ lệch kéo theo chiều dọc, số ô bàn; âm = khối nằm phía trên ngón tay")
	auto := flag.Bool("auto-offset", def.AutoOffset, "khối rơi lệch thì tự sửa độ lệch")
	mode := flag.String("drag-mode", wda.DragW3C, "kiểu kéo: w3c (chuỗi chạm từng bước) hoặc xctest (lệnh kéo sẵn của XCTest); thử xctest nếu khối không nhấc lên")
	steps := flag.Int("steps", def.Steps, "số bước di chuyển ngón tay khi kéo")
	hold := flag.Int("hold", def.HoldMs, "giữ ngón tay ở đầu và cuối đường kéo (ms)")
	step := flag.Int("step", def.StepMs, "thời gian mỗi bước kéo (ms)")
	wait := flag.Duration("wait", def.Wait, "chờ sau khi thả tay rồi mới chụp lại")
	poll := flag.Duration("poll", def.Poll, "khoảng giữa 2 lần chụp khi chờ màn hình đứng yên")
	settle := flag.Duration("settle-timeout", def.SettleTimeout, "chờ hiệu ứng tối đa bấy lâu rồi đọc luôn")
	stableDiff := flag.Float64("stable-diff", def.StableDiff, "2 khung chênh độ sáng trung bình dưới mức này (0-255) thì coi là đứng yên")
	maxMoves := flag.Int("max-moves", 0, "số lần đặt khối tối đa (dry-run: số lần gợi ý); 0 = chơi tới khi thua")
	maxMis := flag.Int("max-mismatch", def.MaxMismatch, "dừng nếu chừng này lần liên tiếp khối không rơi đúng chỗ")
	debug := flag.String("debug-dir", def.DebugDir, "lưu ảnh màn hình khi dừng bất thường vào đây")
	calibPath := flag.String("calib", "calib.json", "file lưu độ lệch/thời gian kéo đã chỉnh (đọc lúc đầu, ghi lúc dừng); \"\" = không dùng")
	topK := flag.Int("topk", 6, "lookahead: số ứng viên (0 = tắt)")
	samples := flag.Int("samples", 8, "lookahead: số bộ khối mẫu")
	flag.Parse()

	set := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { set[f.Name] = true })

	cfg := def
	cfg.DryRun, cfg.AutoOffset = *dry, *auto
	cfg.DragOffset = wda.Point{X: *ox, Y: *oy}
	cfg.Steps, cfg.HoldMs, cfg.StepMs = *steps, *hold, *step
	cfg.Wait, cfg.Poll, cfg.SettleTimeout, cfg.StableDiff = *wait, *poll, *settle, *stableDiff
	cfg.MaxMoves, cfg.MaxMismatch, cfg.DebugDir = *maxMoves, *maxMis, *debug

	// thông số đã lưu: chỉ dùng cho cờ không truyền trên dòng lệnh
	if *calibPath != "" {
		if b, err := os.ReadFile(*calibPath); err == nil {
			var s saved
			if err := json.Unmarshal(b, &s); err != nil {
				fail(fmt.Errorf("đọc %s: %w", *calibPath, err))
			}
			if !set["offset-x"] {
				cfg.DragOffset.X = s.OffsetX
			}
			if !set["offset-y"] {
				cfg.DragOffset.Y = s.OffsetY
			}
			if !set["drag-mode"] && s.DragMode != "" {
				*mode = s.DragMode
			}
			if !set["steps"] && s.Steps > 0 {
				cfg.Steps = s.Steps
			}
			if !set["hold"] && s.HoldMs > 0 {
				cfg.HoldMs = s.HoldMs
			}
			if !set["step"] && s.StepMs > 0 {
				cfg.StepMs = s.StepMs
			}
			fmt.Printf("Dùng thông số trong %s: độ lệch (%.2f, %.2f) ô, kéo kiểu %s\n", *calibPath, cfg.DragOffset.X, cfg.DragOffset.Y, *mode)
		} else if !errors.Is(err, os.ErrNotExist) {
			fail(err)
		}
	}

	if *mode != wda.DragW3C && *mode != wda.DragXCTest {
		fail(fmt.Errorf("-drag-mode phải là %s hoặc %s", wda.DragW3C, wda.DragXCTest))
	}
	dev := wda.NewWDA(*url)
	dev.DragMode = *mode
	t0 := time.Now()
	if err := dev.Connect(); err != nil {
		fail(fmt.Errorf("không kết nối được WDA ở %s (WDA đã chạy và iproxy 8100 8100 chưa?): %w", *url, err))
	}
	fmt.Printf("Đã kết nối WDA (%v, scale %.2f).\n", time.Since(t0).Round(time.Millisecond), dev.Scale())
	if cfg.DryRun {
		fmt.Println("Dry-run: bot chỉ gợi ý, bạn tự kéo khối. Ctrl+C để dừng.")
	} else {
		fmt.Println("Bắt đầu tự chơi. Ctrl+C để dừng.")
	}

	sv := solver.New(engine.DefaultRules(), engine.NewPieceSet(engine.DefaultShapes), solver.DefaultWeights())
	sv.TopK, sv.Samples = *topK, *samples
	loop := play.New(dev, sv, cfg, os.Stdout)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st := loop.Run(ctx)

	fmt.Printf("\nDừng: %s.\n", st.Reason)
	if st.Err != nil {
		fmt.Printf("Chi tiết: %v\n", st.Err)
	}
	if st.Saved != "" {
		fmt.Printf("Ảnh màn hình lúc dừng: %s\n", st.Saved)
	}
	verb := "Đã kéo"
	if cfg.DryRun {
		verb = "Đã gợi ý"
	}
	fmt.Printf("%s %d lượt, khối rơi sai chỗ %d lần, combo cao nhất %d, điểm bot tự tính %d (luật điểm chưa đối chiếu với game).\n",
		verb, st.Moves, st.Mismatches, st.MaxCombo, st.Score)
	if st.Offset != cfg.DragOffset {
		fmt.Printf("Độ lệch kéo đã tự sửa thành (%.2f, %.2f) ô.\n", st.Offset.X, st.Offset.Y)
	}
	if *calibPath != "" && !cfg.DryRun && st.Moves > 0 {
		s := saved{OffsetX: st.Offset.X, OffsetY: st.Offset.Y, DragMode: *mode, Steps: cfg.Steps, HoldMs: cfg.HoldMs, StepMs: cfg.StepMs}
		b, _ := json.MarshalIndent(s, "", "  ")
		if err := os.WriteFile(*calibPath, b, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "không ghi được", *calibPath, err)
		}
	}
	if st.Reason == play.ReasonMismatch && st.Mismatches == st.Moves {
		fmt.Println("\nChưa lần kéo nào đặt được khối, kể cả khi dò độ lệch: nhiều khả năng game không nhận kiểu kéo này.")
		fmt.Println("Xem ảnh *-before.png / *-after.png trong", cfg.DebugDir, "rồi thử lần lượt:")
		fmt.Println("  go run ./block-blast/cmd/play -max-moves 3 -drag-mode xctest")
		fmt.Println("  go run ./block-blast/cmd/play -max-moves 3 -hold 300 -step 30")
		fmt.Println("  go run ./block-blast/cmd/play -max-moves 3 -drag-mode xctest -hold 500")
	}
	if st.Reason == play.ReasonDeviceError || st.Reason == play.ReasonMismatch {
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "lỗi:", err)
	os.Exit(1)
}
