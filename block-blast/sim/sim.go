// Package sim cho bot tự chơi nhiều ván để so sánh heuristic.
package sim

import (
	"sort"
	"sync"

	"github.com/duongbui234/game-bots/block-blast/engine"
	"github.com/duongbui234/game-bots/block-blast/solver"
)

type GameStats struct {
	Seed        int64
	Score       int
	Placements  int
	Hands       int
	MaxCombo    int
	ComboBreaks int
	ClearMoves  int  // số lần đặt có clear
	GameOver    bool // false = dừng vì chạm MaxHands
	// LongestStreak: số lần clear liên tiếp nhiều nhất mà combo không bị vỡ
	LongestStreak int
}

// Play chạy một ván. Hand được sinh độc lập với state nên cùng seed = cùng chuỗi khối
// cho mọi bot => so sánh theo cặp công bằng.
func Play(sv *solver.Solver, seed int64, maxHands int) GameStats {
	d := engine.NewDealer(sv.Set, seed)
	st := engine.State{}
	gs := GameStats{Seed: seed}
	streak := 0
	for gs.Hands < maxHands {
		h := d.Deal()
		gs.Hands++
		plan := sv.Solve(st, h)
		for _, m := range plan.Moves {
			var res engine.StepResult
			st, res = sv.Rules.Apply(st, m.Mask)
			gs.Placements++
			if res.Lines > 0 {
				gs.ClearMoves++
				streak++
				if streak > gs.LongestStreak {
					gs.LongestStreak = streak
				}
			}
			if res.Broken {
				gs.ComboBreaks++
				streak = 0
			}
			if st.Combo > gs.MaxCombo {
				gs.MaxCombo = st.Combo
			}
		}
		if plan.Dead || len(plan.Moves) < 3 {
			gs.GameOver = true
			break
		}
	}
	gs.Score = st.Score
	return gs
}

type Summary struct {
	Name                   string
	Games                  int
	Mean, Median, Min, Max float64
	MeanHands              float64
	GameOverRate           float64
	MeanMaxCombo           float64
	MeanLongestStreak      float64
	BreaksPer100Moves      float64
	PointsPerHand          float64
	Results                []GameStats
}

// Run chạy n ván song song, mỗi worker có Solver riêng (newSolver phải tạo mới).
func Run(name string, newSolver func() *solver.Solver, seeds []int64, maxHands, workers int) Summary {
	res := make([]GameStats, len(seeds))
	var wg sync.WaitGroup
	ch := make(chan int)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sv := newSolver()
			for i := range ch {
				res[i] = Play(sv, seeds[i], maxHands)
			}
		}()
	}
	for i := range seeds {
		ch <- i
	}
	close(ch)
	wg.Wait()
	return Summarize(name, res)
}

func Summarize(name string, res []GameStats) Summary {
	s := Summary{Name: name, Games: len(res), Results: res}
	if len(res) == 0 {
		return s
	}
	scores := make([]float64, len(res))
	var hands, moves, breaks, pts float64
	for i, r := range res {
		scores[i] = float64(r.Score)
		s.Mean += float64(r.Score)
		hands += float64(r.Hands)
		moves += float64(r.Placements)
		breaks += float64(r.ComboBreaks)
		pts += float64(r.Score)
		if r.GameOver {
			s.GameOverRate++
		}
		s.MeanMaxCombo += float64(r.MaxCombo)
		s.MeanLongestStreak += float64(r.LongestStreak)
	}
	n := float64(len(res))
	sort.Float64s(scores)
	s.Mean /= n
	s.Median = scores[len(scores)/2]
	s.Min, s.Max = scores[0], scores[len(scores)-1]
	s.MeanHands = hands / n
	s.GameOverRate /= n
	s.MeanMaxCombo /= n
	s.MeanLongestStreak /= n
	if moves > 0 {
		s.BreaksPer100Moves = 100 * breaks / moves
	}
	if hands > 0 {
		s.PointsPerHand = pts / hands
	}
	return s
}
