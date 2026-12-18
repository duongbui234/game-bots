// Package wda điều khiển iPhone qua WebDriverAgent (WDA) HTTP API.
//
// Không phụ thuộc Mac hay Linux: chỉ cần một URL WDA, ví dụ http://localhost:8100
// sau khi chạy WDA (Xcode trên Mac, hoặc `ios runwda` + `ios forward 8100 8100`
// của go-ios trên Linux).
package wda

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"time"
)

// Point là toạ độ theo pixel của ảnh chụp màn hình.
type Point struct{ X, Y float64 }

// Device là thứ bot cần từ điện thoại. Có thể thay bằng Android (adb) sau này.
type Device interface {
	Screenshot() (image.Image, error)
	// Drag kéo ngón tay qua các điểm (pixel ảnh chụp), giữ ở điểm đầu holdMs ms.
	Drag(path []Point, holdMs, stepMs int) error
}

// Kiểu kéo.
const (
	// DragW3C: chuỗi W3C pointer actions (chạm, giữ, đi từng bước, thả).
	DragW3C = "w3c"
	// DragXCTest: lệnh kéo sẵn của XCTest qua /wda/pressAndDragWithVelocity
	// (nhấn giữ, kéo thẳng với vận tốc cố định, giữ, thả). Một số game chỉ nhận kiểu này.
	DragXCTest = "xctest"
)

type WDA struct {
	BaseURL  string
	HTTP     *http.Client
	DragMode string // DragW3C (mặc định) hoặc DragXCTest
	session  string
	scale    float64 // pixel ảnh chụp / point của WDA (vd 3 trên iPhone Pro)
}

func NewWDA(baseURL string) *WDA {
	return &WDA{BaseURL: baseURL, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

type wdaResp struct {
	Value     json.RawMessage `json:"value"`
	SessionID string          `json:"sessionId"`
}

func (w *WDA) do(method, path string, body any) (*wdaResp, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, w.BaseURL+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := w.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("WDA %s %s: %d %s", method, path, res.StatusCode, truncate(raw, 300))
	}
	var r wdaResp
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("WDA %s %s: %w", method, path, err)
	}
	return &r, nil
}

func truncate(b []byte, n int) string {
	if len(b) > n {
		return string(b[:n]) + "..."
	}
	return string(b)
}

// Connect tạo session và tính tỉ lệ pixel/point.
func (w *WDA) Connect() error {
	r, err := w.do("POST", "/session", map[string]any{"capabilities": map[string]any{}})
	if err != nil {
		return err
	}
	w.session = r.SessionID
	if w.session == "" {
		var v struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(r.Value, &v)
		w.session = v.SessionID
	}
	if w.session == "" {
		return fmt.Errorf("WDA không trả sessionId")
	}
	r, err = w.do("GET", "/session/"+w.session+"/window/size", nil)
	if err != nil {
		return err
	}
	var sz struct{ Width, Height float64 }
	if err := json.Unmarshal(r.Value, &sz); err != nil || sz.Width == 0 {
		return fmt.Errorf("không đọc được window size: %v", err)
	}
	img, err := w.Screenshot()
	if err != nil {
		return err
	}
	w.scale = float64(img.Bounds().Dx()) / sz.Width
	return nil
}

func (w *WDA) Scale() float64 { return w.scale }

func (w *WDA) Screenshot() (image.Image, error) {
	r, err := w.do("GET", "/screenshot", nil)
	if err != nil {
		return nil, err
	}
	var b64 string
	if err := json.Unmarshal(r.Value, &b64); err != nil {
		return nil, err
	}
	png, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(png))
	return img, err
}

// ToPoints đổi pixel ảnh chụp sang point của WDA.
func (w *WDA) ToPoints(p Point) Point {
	if w.scale == 0 {
		return p
	}
	return Point{X: p.X / w.scale, Y: p.Y / w.scale}
}

// Drag kéo ngón tay qua các điểm (pixel ảnh chụp). Kiểu W3C đi qua từng điểm,
// mỗi bước stepMs; kiểu XCTest chỉ dùng điểm đầu và cuối, đi hết đường trong
// khoảng (số điểm - 1) × stepMs.
func (w *WDA) Drag(path []Point, holdMs, stepMs int) error {
	if w.session == "" || w.scale == 0 {
		return fmt.Errorf("chưa Connect")
	}
	if len(path) < 2 {
		return fmt.Errorf("cần ít nhất 2 điểm")
	}
	if w.DragMode == DragXCTest {
		return w.dragXCTest(path, holdMs, stepMs)
	}
	pt := func(p Point) (int, int) { return int(p.X/w.scale + 0.5), int(p.Y/w.scale + 0.5) }
	x0, y0 := pt(path[0])
	acts := []map[string]any{
		{"type": "pointerMove", "duration": 0, "x": x0, "y": y0},
		{"type": "pointerDown", "button": 0},
		{"type": "pause", "duration": holdMs},
	}
	for _, p := range path[1:] {
		x, y := pt(p)
		acts = append(acts, map[string]any{"type": "pointerMove", "duration": stepMs, "x": x, "y": y})
	}
	acts = append(acts,
		map[string]any{"type": "pause", "duration": holdMs},
		map[string]any{"type": "pointerUp", "button": 0})
	body := map[string]any{"actions": []map[string]any{{
		"type": "pointer", "id": "finger1",
		"parameters": map[string]any{"pointerType": "touch"},
		"actions":    acts,
	}}}
	_, err := w.do("POST", "/session/"+w.session+"/actions", body)
	return err
}

func (w *WDA) dragXCTest(path []Point, holdMs, stepMs int) error {
	a, b := w.ToPoints(path[0]), w.ToPoints(path[len(path)-1])
	dist := math.Hypot(b.X-a.X, b.Y-a.Y)
	dur := float64((len(path)-1)*stepMs) / 1000
	if dur <= 0 {
		dur = 0.2
	}
	vel := dist / dur // point/giây
	if vel < 50 {
		vel = 50
	}
	body := map[string]any{
		"fromX": a.X, "fromY": a.Y, "toX": b.X, "toY": b.Y,
		"pressDuration": float64(holdMs) / 1000,
		"holdDuration":  float64(holdMs) / 1000,
		"velocity":      vel,
	}
	_, err := w.do("POST", "/session/"+w.session+"/wda/pressAndDragWithVelocity", body)
	return err
}

// Interpolate chia đoạn a→b thành n bước đều (không gồm a, gồm b).
func Interpolate(a, b Point, n int) []Point {
	out := make([]Point, 0, n)
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		out = append(out, Point{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t})
	}
	return out
}
