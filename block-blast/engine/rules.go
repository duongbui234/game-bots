package engine

import "math/bits"

// Rules gom các tham số luật chưa được xác nhận chính thức, để chỉnh khi
// đo được trên game thật (xem README "Luật đã xác nhận / đoán").
type Rules struct {
	PointsPerCell int // điểm mỗi ô khi đặt khối
	LineBase      int // hệ số 10 trong công thức clear
	// ComboWindow: sau một lần clear, phải clear lại trong tối đa ComboWindow lần đặt
	// tiếp theo, nếu không combo về 0. 3 = "mỗi lượt 3 khối phải ăn ít nhất 1 lần".
	ComboWindow int
	// ComboByLines: true => combo tăng theo số line clear; false => +1 mỗi lần clear.
	ComboByLines  bool
	AllClearBonus int // thưởng khi bàn trống sạch sau clear (đoán)
}

// DefaultRules: công thức điểm theo blockblastonline.me (bản web), cửa sổ combo 3.
func DefaultRules() Rules {
	return Rules{PointsPerCell: 1, LineBase: 10, ComboWindow: 3, ComboByLines: true, AllClearBonus: 300}
}

// State là trạng thái game giữa các lần đặt khối.
type State struct {
	Board           uint64
	Combo           int // mức combo hiện tại (0 = không có chuỗi)
	MovesSinceClear int // số lần đặt liên tiếp không clear kể từ lần clear gần nhất
	Score           int
}

// StepResult mô tả kết quả một lần đặt.
type StepResult struct {
	Lines  int // tổng số hàng + cột bị xoá
	Gain   int
	Clear  uint64
	Broken bool // lần đặt này làm mất combo
}

// ClearPoints: 10 × [L×combo_trước + L(L+1)/2] (khi ComboByLines).
func (r *Rules) ClearPoints(lines, comboBefore int) int {
	if lines == 0 {
		return 0
	}
	return r.LineBase * (lines*comboBefore + lines*(lines+1)/2)
}

// Apply đặt mask (giả định hợp lệ: mask&s.Board==0) và trả về trạng thái mới.
func (r *Rules) Apply(s State, mask uint64) (State, StepResult) {
	b := s.Board | mask
	clear, rows, cols := FullLines(b)
	lines := rows + cols
	res := StepResult{Lines: lines, Clear: clear}
	gain := r.PointsPerCell * bits.OnesCount64(mask)
	ns := s
	if lines > 0 {
		b &^= clear
		gain += r.ClearPoints(lines, s.Combo)
		if r.ComboByLines {
			ns.Combo += lines
		} else {
			ns.Combo++
		}
		ns.MovesSinceClear = 0
		if b == 0 {
			gain += r.AllClearBonus
		}
	} else {
		ns.MovesSinceClear++
		if ns.Combo > 0 && ns.MovesSinceClear >= r.ComboWindow {
			ns.Combo = 0
			res.Broken = true
		}
	}
	ns.Board = b
	ns.Score += gain
	res.Gain = gain
	return ns, res
}
