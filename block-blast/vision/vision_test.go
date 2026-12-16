package vision

import (
	"image"
	_ "image/png"
	"os"
	"testing"

	"github.com/duongbui234/game-bots/block-blast/engine"
)

func load(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// Ảnh thật đầu tiên (theme hồng, 588x1280, điểm 61287).
func TestParsePink61287(t *testing.T) {
	set := engine.NewPieceSet(engine.DefaultShapes)
	res, err := Parse(load(t, "testdata/pink_61287.png"), set, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	want, _ := engine.ParseBoard(`
........
........
#.######
..######
..######
..######
..######
..######`)
	if res.Board != uint64(want) {
		t.Fatalf("bàn sai:\n%s\nchroma=%v", engine.Board(res.Board), res.Chroma)
	}
	names := [3]string{"S4d", "I5v", "I4v"}
	for i, n := range names {
		if res.Pieces[i] == nil || res.Pieces[i].Name != n {
			t.Errorf("slot %d: muốn %s, đọc được %q", i, n, res.PieceArt[i])
		}
	}
	// slot phải theo thứ tự trái -> phải và nằm dưới bàn
	for i := 0; i < 3; i++ {
		if res.Slots[i].Y <= float64(res.BoardRect.Max.Y) {
			t.Errorf("slot %d không nằm dưới bàn: %+v", i, res.Slots[i])
		}
		if i > 0 && res.Slots[i].X <= res.Slots[i-1].X {
			t.Errorf("slot không theo thứ tự trái->phải")
		}
	}
	t.Logf("board rect %v, cell %.1f, slots %+v", res.BoardRect, res.Cell, res.Slots)
}

// scale phóng/thu ảnh kiểu nearest-neighbor để kiểm tra không phụ thuộc độ phân giải.
func scale(src image.Image, f float64) image.Image {
	b := src.Bounds()
	w, h := int(float64(b.Dx())*f), int(float64(b.Dy())*f)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(x, y, src.At(b.Min.X+int(float64(x)/f), b.Min.Y+int(float64(y)/f)))
		}
	}
	return dst
}

func TestParseResolutionIndependent(t *testing.T) {
	set := engine.NewPieceSet(engine.DefaultShapes)
	base := load(t, "testdata/pink_61287.png")
	ref, err := Parse(base, set, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []float64{0.66, 1.99} { // ~390px và ~1170px chiều ngang (cỡ ảnh WDA)
		res, err := Parse(scale(base, f), set, DefaultParams())
		if err != nil {
			t.Fatalf("scale %.2f: %v", f, err)
		}
		if res.Board != ref.Board {
			t.Errorf("scale %.2f: bàn khác:\n%s", f, engine.Board(res.Board))
		}
		for i := range res.Pieces {
			if res.Pieces[i] != ref.Pieces[i] {
				t.Errorf("scale %.2f slot %d: %q", f, i, res.PieceArt[i])
			}
		}
	}
}
