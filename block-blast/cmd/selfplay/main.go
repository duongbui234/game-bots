// selfplay: cho bot tự chơi và so sánh các preset heuristic.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/duongbui234/game-bots/block-blast/engine"
	"github.com/duongbui234/game-bots/block-blast/sim"
	"github.com/duongbui234/game-bots/block-blast/solver"
)

func presets() map[string]solver.Weights {
	d := solver.DefaultWeights()
	greedy := solver.Weights{Score: 1, DeathPenalty: -1e6}
	noCombo := d
	noCombo.ComboKeep, noCombo.ComboUrgent = 0, 0
	safe := d
	safe.DeadRisk, safe.Holes, safe.BigFit = -5000, -40, 60
	comboHeavy := d
	comboHeavy.ComboKeep, comboHeavy.ComboUrgent, comboHeavy.NearLines = 40, -120, 12
	safeDanger := safe
	safeDanger.ComboDanger = 1
	safeDangerHalf := safe
	safeDangerHalf.ComboDanger = 0.5
	comboDanger := comboHeavy
	comboDanger.ComboDanger = 1
	return map[string]solver.Weights{
		"greedy": greedy, "default": d, "nocombo": noCombo, "safe": safe, "combo": comboHeavy,
		"safe-danger": safeDanger, "safe-danger50": safeDangerHalf, "combo-danger": comboDanger,
	}
}

func main() {
	games := flag.Int("games", 40, "số ván mỗi preset")
	maxHands := flag.Int("max", 300, "số lượt (bộ 3 khối) tối đa mỗi ván")
	which := flag.String("presets", "greedy,nocombo,default,combo,safe", "danh sách preset")
	topK := flag.Int("topk", 0, "lookahead: số ứng viên (0 = tắt)")
	samples := flag.Int("samples", 0, "lookahead: số bộ khối mẫu")
	extra := flag.Bool("extra", false, "bật thêm khối 1x1 và khối chéo")
	window := flag.Int("window", 3, "ComboWindow")
	workers := flag.Int("workers", runtime.NumCPU(), "số goroutine")
	seed0 := flag.Int64("seed", 1000, "seed đầu")
	csvPath := flag.String("csv", "", "ghi kết quả từng ván ra CSV (preset,seed,score,hands,gameover,maxcombo)")
	flag.Parse()

	defs := engine.DefaultShapes
	if *extra {
		defs = append(append([]engine.ShapeDef{}, defs...), engine.ExtraShapes...)
	}
	set := engine.NewPieceSet(defs)
	rules := engine.DefaultRules()
	rules.ComboWindow = *window

	seeds := make([]int64, *games)
	for i := range seeds {
		seeds[i] = *seed0 + int64(i)
	}
	ps := presets()
	var csvF *os.File
	if *csvPath != "" {
		var err error
		csvF, err = os.Create(*csvPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer csvF.Close()
		fmt.Fprintln(csvF, "preset,seed,score,hands,gameover,maxcombo")
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintf(tw, "preset\tgames\tmean\tmedian\tmin\tmax\tpts/hand\thands\tgameover%%\tmaxCombo\tstreak\tbreaks/100\ttime\t\n")
	for _, name := range strings.Split(*which, ",") {
		w, ok := ps[name]
		if !ok {
			fmt.Fprintln(os.Stderr, "không có preset", name)
			os.Exit(1)
		}
		t0 := time.Now()
		s := sim.Run(name, func() *solver.Solver {
			sv := solver.New(rules, set, w)
			sv.TopK, sv.Samples = *topK, *samples
			return sv
		}, seeds, *maxHands, *workers)
		if csvF != nil {
			for _, r := range s.Results {
				fmt.Fprintf(csvF, "%s,%d,%d,%d,%t,%d\n", name, r.Seed, r.Score, r.Hands, r.GameOver, r.MaxCombo)
			}
		}
		fmt.Fprintf(tw, "%s\t%d\t%.0f\t%.0f\t%.0f\t%.0f\t%.1f\t%.0f\t%.0f\t%.1f\t%.1f\t%.2f\t%s\t\n",
			name, s.Games, s.Mean, s.Median, s.Min, s.Max, s.PointsPerHand, s.MeanHands,
			100*s.GameOverRate, s.MeanMaxCombo, s.MeanLongestStreak, s.BreaksPer100Moves,
			time.Since(t0).Round(time.Millisecond))
	}
	tw.Flush()
}
