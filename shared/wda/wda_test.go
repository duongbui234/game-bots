package wda

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fake WDA: màn 390x844 point, ảnh chụp 1170x2532 pixel (scale 3).
func fakeWDA(t *testing.T, gotActions *map[string]any) *httptest.Server {
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1170, 2532)))
	shot := base64.StdEncoding.EncodeToString(buf.Bytes())
	mux := http.NewServeMux()
	mux.HandleFunc("/session", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"sessionId": "S1", "value": map[string]any{"sessionId": "S1"}})
	})
	mux.HandleFunc("/session/S1/window/size", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"value": map[string]any{"width": 390, "height": 844}})
	})
	mux.HandleFunc("/screenshot", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"value": shot})
	})
	mux.HandleFunc("/session/S1/actions", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, gotActions)
		json.NewEncoder(w).Encode(map[string]any{"value": nil})
	})
	return httptest.NewServer(mux)
}

func TestWDAConnectAndDrag(t *testing.T) {
	var acts map[string]any
	srv := fakeWDA(t, &acts)
	defer srv.Close()
	w := NewWDA(srv.URL)
	if err := w.Connect(); err != nil {
		t.Fatal(err)
	}
	if w.Scale() != 3 {
		t.Fatalf("scale=%v", w.Scale())
	}
	if err := w.Drag([]Point{{300, 2100}, {600, 900}}, 80, 15); err != nil {
		t.Fatal(err)
	}
	seq := acts["actions"].([]any)[0].(map[string]any)["actions"].([]any)
	first := seq[0].(map[string]any)
	if first["x"].(float64) != 100 || first["y"].(float64) != 700 {
		t.Fatalf("toạ độ phải đổi pixel->point: %v", first)
	}
	if seq[len(seq)-1].(map[string]any)["type"] != "pointerUp" {
		t.Fatal("phải kết thúc bằng pointerUp")
	}
}
