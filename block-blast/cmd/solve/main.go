// solve: nhận bàn + 3 khối + trạng thái combo, in ra thứ tự đặt tối ưu.
// Đây là điểm nối với phần vision/control sau này (vision -> JSON -> solve -> drag).
//
// Ví dụ:
//
//	go run ./cmd/solve -board board.txt -pieces O3,I5h,L4a -combo 4 -msc 1
//	go run ./cmd/solve -board board.txt -pieces "###/#..,I3h,O2"   (khối vẽ tay bằng '#' '/' '.')
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"strings"

	"github.com/duongbui234/game-bots/block-blast/engine"
	"github.com/duongbui234/game-bots/block-blast/solver"
	"github.com/duongbui234/game-bots/block-blast/vision"
)

type out struct {
	Moves []struct {
		Slot  int    `json:"slot"`
		Piece string `json:"piece"`
		Row   int    `json:"row"`
		Col   int    `json:"col"`
	} `json:"moves"`
	Gain  int    `json:"gain"`
	Dead  bool   `json:"dead"`
	Combo int    `json:"combo_after"`
	Board string `json:"board_after"`
}

func main() {
	imgPath := flag.String("img", "", "ảnh chụp màn hình (PNG): đọc bàn + 3 khối từ ảnh, bỏ qua -board/-pieces")
	boardPath := flag.String("board", "", "file bàn 8 dòng ('#' = có khối, '.' = trống); bỏ trống = bàn rỗng")
	pieces := flag.String("pieces", "", "3 khối, cách nhau dấu phẩy: tên (O3, I5h...) hoặc hình vẽ '##/#.'")
	combo := flag.Int("combo", 0, "mức combo hiện tại")
	msc := flag.Int("msc", 0, "số lần đặt không clear kể từ lần clear gần nhất")
	topK := flag.Int("topk", 6, "lookahead ứng viên (0 = tắt)")
	samples := flag.Int("samples", 8, "lookahead số bộ khối mẫu")
	asJSON := flag.Bool("json", false, "in JSON")
	flag.Parse()

	set := engine.NewPieceSet(engine.DefaultShapes)
	var b engine.Board
	if *boardPath != "" {
		raw, err := os.ReadFile(*boardPath)
		check(err)
		b, err = engine.ParseBoard(string(raw))
		check(err)
	}
	var h engine.Hand
	if *imgPath != "" {
		f, err := os.Open(*imgPath)
		check(err)
		img, _, err := image.Decode(f)
		f.Close()
		check(err)
		res, err := vision.Parse(img, set, vision.DefaultParams())
		check(err)
		b, h = engine.Board(res.Board), res.Pieces
		if !*asJSON {
			fmt.Printf("Đọc từ ảnh: khối %q %q %q\n%s\n", res.PieceArt[0], res.PieceArt[1], res.PieceArt[2], b)
		}
		*pieces = ""
	}
	parts := strings.Split(*pieces, ",")
	if len(parts) > 3 {
		check(fmt.Errorf("tối đa 3 khối"))
	}
	for i, s := range parts {
		s = strings.TrimSpace(s)
		if *imgPath != "" || s == "" || s == "-" {
			continue
		}
		if p, ok := set.ByName[s]; ok {
			h[i] = p
			continue
		}
		p, err := engine.ParsePiece(fmt.Sprintf("custom%d", i), s)
		check(err)
		p.ID = 1000 + i
		h[i] = p
	}
	sv := solver.New(engine.DefaultRules(), set, solver.DefaultWeights())
	sv.TopK, sv.Samples = *topK, *samples
	st := engine.State{Board: uint64(b), Combo: *combo, MovesSinceClear: *msc}
	p := sv.Solve(st, h)

	var o out
	o.Gain, o.Dead, o.Combo, o.Board = p.Gain, p.Dead, p.Final.Combo, engine.Board(p.Final.Board).String()
	for _, m := range p.Moves {
		o.Moves = append(o.Moves, struct {
			Slot  int    `json:"slot"`
			Piece string `json:"piece"`
			Row   int    `json:"row"`
			Col   int    `json:"col"`
		}{m.Slot, h[m.Slot].Name, m.Row, m.Col})
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		check(enc.Encode(o))
		return
	}
	s := st
	for i, m := range p.Moves {
		var res engine.StepResult
		s, res = sv.Rules.Apply(s, m.Mask)
		fmt.Printf("%d) khối #%d (%s) -> hàng %d, cột %d   +%d điểm, xoá %d line, combo %d\n",
			i+1, m.Slot+1, h[m.Slot].Name, m.Row, m.Col, res.Gain, res.Lines, s.Combo)
		fmt.Print(engine.Board(s.Board).String())
	}
	if p.Dead {
		fmt.Println("Không đặt được hết 3 khối: game over.")
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "lỗi:", err)
		os.Exit(1)
	}
}
