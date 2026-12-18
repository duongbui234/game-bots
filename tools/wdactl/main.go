// wdactl: kiểm tra kết nối WDA trước khi cho bot chạy.
//
//	wdactl -wda http://localhost:8100 ping
//	wdactl shot board.png          # lưu ảnh chụp (dùng làm dữ liệu cho phần vision)
//	wdactl drag 300 2100 600 900   # kéo thử theo pixel ảnh chụp
//	wdactl -mode xctest -hold 300 -after after.png drag 300 2100 600 900
package main

import (
	"flag"
	"fmt"
	"image/png"
	"os"
	"strconv"
	"time"

	"github.com/duongbui234/game-bots/shared/wda"
)

func main() {
	url := flag.String("wda", "http://localhost:8100", "địa chỉ WebDriverAgent")
	mode := flag.String("mode", wda.DragW3C, "kiểu kéo: w3c hoặc xctest")
	hold := flag.Int("hold", 80, "giữ ở đầu/cuối đường kéo (ms)")
	step := flag.Int("step", 15, "thời gian mỗi bước (ms)")
	steps := flag.Int("steps", 12, "số bước")
	after := flag.String("after", "", "drag: chụp màn hình sau khi kéo, lưu vào file này")
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		fmt.Println("lệnh: ping | shot <file.png> | drag x1 y1 x2 y2")
		os.Exit(2)
	}
	w := wda.NewWDA(*url)
	w.DragMode = *mode
	t0 := time.Now()
	check(w.Connect())
	switch args[0] {
	case "ping":
		img, err := w.Screenshot()
		check(err)
		fmt.Printf("ok: ảnh %dx%d, scale %.2f, connect %v\n", img.Bounds().Dx(), img.Bounds().Dy(), w.Scale(), time.Since(t0).Round(time.Millisecond))
		t1 := time.Now()
		_, err = w.Screenshot()
		check(err)
		fmt.Printf("thời gian chụp 1 ảnh: %v\n", time.Since(t1).Round(time.Millisecond))
	case "shot":
		if len(args) < 2 {
			check(fmt.Errorf("thiếu tên file"))
		}
		img, err := w.Screenshot()
		check(err)
		f, err := os.Create(args[1])
		check(err)
		defer f.Close()
		check(png.Encode(f, img))
	case "drag":
		if len(args) < 5 {
			check(fmt.Errorf("cần x1 y1 x2 y2"))
		}
		var v [4]float64
		for i := range v {
			x, err := strconv.ParseFloat(args[i+1], 64)
			check(err)
			v[i] = x
		}
		a, b := wda.Point{X: v[0], Y: v[1]}, wda.Point{X: v[2], Y: v[3]}
		path := append([]wda.Point{a}, wda.Interpolate(a, b, *steps)...)
		check(w.Drag(path, *hold, *step))
		pa, pb := w.ToPoints(a), w.ToPoints(b)
		fmt.Printf("đã kéo (%s): (%.0f,%.0f) -> (%.0f,%.0f) point\n", *mode, pa.X, pa.Y, pb.X, pb.Y)
		if *after != "" {
			time.Sleep(500 * time.Millisecond)
			img, err := w.Screenshot()
			check(err)
			f, err := os.Create(*after)
			check(err)
			defer f.Close()
			check(png.Encode(f, img))
		}
	default:
		check(fmt.Errorf("lệnh lạ: %s", args[0]))
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "lỗi:", err)
		os.Exit(1)
	}
}
