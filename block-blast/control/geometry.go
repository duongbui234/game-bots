// Package control: hình học màn hình Block Blast (vị trí bàn, ô, slot, drag offset).
// Phần nói chuyện với điện thoại nằm ở shared/wda.
package control

import (
	"encoding/json"
	"os"

	"github.com/duongbui234/game-bots/shared/wda"
)

// Point là toạ độ pixel ảnh chụp (alias của wda.Point).
type Point = wda.Point

// Calib là thông số màn hình cho một máy (theo pixel ảnh chụp). Đo một lần, lưu file.
type Calib struct {
	BoardX, BoardY float64  // góc trên-trái của ô (0,0)
	Cell           float64  // cạnh một ô trên bàn
	Slots          [3]Point // tâm 3 khối đang chờ (chỗ đặt ngón tay để nhấc khối)
	// DragOffset: khi kéo, tâm khối (bounding box, đã phóng to bằng ô bàn) nằm ở
	// ngón tay + DragOffset. Game vẽ khối phía trên ngón tay nên Y thường âm.
	// Đo bằng `wdactl calib-offset`.
	DragOffset Point
	Steps      int // số bước di chuyển khi kéo
	HoldMs     int
	StepMs     int
}

func LoadCalib(path string) (*Calib, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Calib
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.Steps == 0 {
		c.Steps = 12
	}
	if c.HoldMs == 0 {
		c.HoldMs = 80
	}
	if c.StepMs == 0 {
		c.StepMs = 15
	}
	return &c, nil
}

func (c *Calib) Save(path string) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(path, b, 0o644)
}

// CellCenter là tâm ô (r,c) trên bàn.
func (c *Calib) CellCenter(r, col int) Point {
	return Point{X: c.BoardX + (float64(col)+0.5)*c.Cell, Y: c.BoardY + (float64(r)+0.5)*c.Cell}
}

// DropFinger: vị trí thả ngón tay để khối kích thước h×w có góc trên-trái ở (r,col).
func (c *Calib) DropFinger(r, col, h, w int) Point {
	center := Point{X: c.BoardX + (float64(col)+float64(w)/2)*c.Cell, Y: c.BoardY + (float64(r)+float64(h)/2)*c.Cell}
	return Point{X: center.X - c.DragOffset.X, Y: center.Y - c.DragOffset.Y}
}

// DragPath: đường kéo từ slot tới điểm thả.
func (c *Calib) DragPath(slot, r, col, h, w int) []Point {
	start := c.Slots[slot]
	end := c.DropFinger(r, col, h, w)
	return append([]Point{start}, wda.Interpolate(start, end, c.Steps)...)
}

// OffsetFromObservation: kéo khối h×w với ngón tay thả ở finger, thấy khối rơi
// vào góc trên-trái (r,col) => suy ra DragOffset.
func (c *Calib) OffsetFromObservation(finger Point, r, col, h, w int) Point {
	center := Point{X: c.BoardX + (float64(col)+float64(w)/2)*c.Cell, Y: c.BoardY + (float64(r)+float64(h)/2)*c.Cell}
	return Point{X: center.X - finger.X, Y: center.Y - finger.Y}
}
