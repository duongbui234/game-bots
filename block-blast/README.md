# block-blast

Bot tự chơi Block Blast (bàn 8x8, mỗi lượt 3 khối). Đã có: **simulator + solver + self-play**, **vision** (đọc bàn và 3 khối từ ảnh chụp), phần hình học kéo thả và **vòng tự chơi** (`cmd/play`). Vòng tự chơi mới chạy với điện thoại giả trong test, chưa chạy trên iPhone thật.

```
engine/       board bitboard, bộ khối, luật tính điểm + combo
solver/       search mọi thứ tự × mọi vị trí, heuristic, lookahead (expectimax rút gọn)
sim/          harness self-play song song
vision/       đọc bàn + khay từ ảnh chụp
control/      hình học màn hình: bàn, ô, slot, drag offset
play/         vòng tự chơi: chụp -> đọc -> giải -> kéo 1 khối -> chờ hiệu ứng -> kiểm tra -> lặp
cmd/play      CLI tự chơi trên iPhone qua WebDriverAgent
cmd/selfplay  so sánh các preset heuristic
cmd/solve     CLI: bàn + 3 khối + combo hiện tại -> thứ tự đặt (điểm nối với vision)
```

## Chạy

```bash
# chạy từ thư mục gốc repo
go test ./block-blast/...
go test ./block-blast/solver -run x -bench . -benchtime 3x
go run ./block-blast/cmd/selfplay -games 40 -max 300                      # không lookahead
go run ./block-blast/cmd/selfplay -games 40 -max 300 -presets safe -topk 6 -samples 8
go run ./block-blast/cmd/solve -board board.txt -pieces O3,I5h,"###/#.." -combo 4 -msc 1
```

`board.txt`: 8 dòng, `#` = có khối, `.` = trống. Khối truyền bằng tên (xem `block-blast/engine/pieces.go`) hoặc vẽ tay `##/#.`.

## Luật: đã xác nhận / đoán

| Luật | Trạng thái |
|---|---|
| Bàn 8x8, 3 khối mỗi lượt, không xoay, đặt xong hết 3 mới ra bộ mới | Chắc chắn (mọi nguồn đều mô tả vậy) |
| Hàng **hoặc** cột đầy thì xoá, hàng+cột cùng lúc đều xoá | Chắc chắn |
| Game over khi còn khối mà không đặt được | Chắc chắn |
| +1 điểm mỗi ô đặt | Nguồn bản web nói vậy; app chưa kiểm |
| Điểm clear = `10 × [L × combo_trước + L(L+1)/2]` (1/2/3/4/5 line = 10/30/60/100/150 khi chưa có combo) | Từ blockblastonline.me (bản web, chính họ nói không chắc khớp app). **Cần đo trên app** |
| Combo tăng theo số line clear | Nguồn trên; nguồn khác (playgama) nói +1 mỗi lần clear → `Rules.ComboByLines` |
| Combo giữ được nếu clear lại trong **3 lần đặt** | Bản web ghi "3 placements to continue a combo"; nguồn khác nói vỡ ngay khi 1 lần không clear → `Rules.ComboWindow` |
| Thưởng clear sạch bàn 300 | Đoán → `Rules.AllClearBonus` |
| Bộ khối (36 hình: thanh 2-5, 2x2, 3x3, 2x3, L 3/4/5 ô, T, S/Z) | Tổng hợp, không có danh sách chính thức. 1x1 và khối chéo để ở `ExtraShapes` |
| Cách random khối | App được cho là có thiên vị (không đều). Sim dùng random đều theo trọng số → khó hơn game thật |

Mọi thứ "đoán" nằm trong `engine.Rules` và `DefaultShapes`, sửa một chỗ là solver dùng luôn. Khi có vision thì có thể đo công thức thật bằng cách so điểm trước/sau mỗi nước.

Nguồn: blockblastonline.me/block-blast-scoring-system, blockblastplay.com/scoring-and-combos, playgama.com (how can you lose a combo), vineeth14.github.io/BlockBlastSolver, dev.to (from-greedy-to-smart, Block Blast solver).

## Solver

- **Bitboard** `uint64`, bit = `row*8+col`. Kiểm tra khối vừa ở đâu bằng bit trick: `FitMask = AND_{ô của khối} (^board >> offset)` → ra tập mọi origin hợp lệ chỉ với vài phép AND, không loop 64 ô.
- **Search vét cạn**: DFS qua mọi thứ tự (bỏ trùng khi 2 khối giống nhau) × mọi vị trí, áp dụng clear/điểm/combo sau từng lần đặt (thứ tự quan trọng vì clear giữa chừng mở chỗ cho khối sau). Leaf eval cache theo `(board, combo, movesSinceClear)`.
- **Giá trị** = điểm game trong lượt + eval bàn cuối:
  - ô trống, ô trống bị cô lập (holes), số biên trống/đầy (transitions)
  - `DeadRisk`: xác suất xấp xỉ lượt sau có khối không đặt được (tính trên toàn bộ bộ khối)
  - `Mobility`: Σ p(khối)·log(1+số chỗ đặt), `BigFit`: còn chỗ cho 3x3 / 1x5 / 5x1
  - **Combo**: `ComboKeep × mức combo` (giữ chuỗi có giá trị vì điểm clear nhân theo combo), `ComboUrgent` phạt khi combo sắp vỡ mà không có hàng/cột gần đầy, `NearLines` thưởng hàng/cột thiếu 1-2 ô
  - game over: `DeathPenalty` rất âm (vẫn ưu tiên đặt được nhiều khối nhất)
- **Lookahead** (`-topk K -samples S`): lấy K trạng thái cuối tốt nhất, mỗi cái bốc S bộ 3 khối ngẫu nhiên (cùng bộ mẫu cho mọi ứng viên), giải tiếp và lấy trung bình. Đây là expectimax 1 tầng rút gọn.

Thời gian mỗi lượt (Xeon 2.3GHz, 1 core): bàn trống ~76ms, bàn giữa ván ~1.3ms; có lookahead 6×8 ~46ms ở bàn giữa ván, trung bình ~180ms/lượt trong self-play. Mac mini sẽ nhanh hơn, và đều nhỏ so với thời gian chụp màn hình + kéo thả.

## Kết quả self-play

40 ván mỗi preset, cùng seed (cùng chuỗi khối) cho mọi preset, dừng ở 300 lượt (điểm của ván chạm 300 lượt bị cắt nên mean là cận dưới).

| preset | mean | median | lượt sống TB | game over trước 300 lượt | combo max TB | chuỗi clear dài nhất TB |
|---|---|---|---|---|---|---|
| greedy (chỉ ham điểm) | 3,011 | 2,120 | 18 | 100% | 20 | 18 |
| nocombo (không tính combo) | 59,043 | 31,670 | 91 | 95% | 76 | 67 |
| default | 53,972 | 37,742 | 89 | 98% | 77 | 69 |
| combo (ưu tiên giữ chuỗi) | 66,088 | 43,944 | 112 | 92% | 80 | 71 |
| safe (ưu tiên sống sót) | 76,016 | 32,348 | 96 | 98% | 92 | 81 |
| **safe + lookahead 6×8** | **283,295** | **171,113** | 167 | 68% | 179 | 158 |
| combo + lookahead 6×8 | 260,793 | 178,521 | 176 | 78% | 180 | 159 |

Nhận xét: với công thức điểm này, gần như toàn bộ điểm đến từ việc giữ chuỗi combo dài, và chuỗi dài lại đến từ việc sống lâu với bàn thoáng. Lookahead tăng điểm trung bình khoảng 4 lần. Phương sai rất lớn vì random đều hay ra 3x3/1x5 liên tục.

### Thử: giảm giá trị giữ chuỗi khi bàn nguy hiểm (`Weights.ComboDanger`)

Ý tưởng: cố giữ chuỗi quá thì dễ game over. Thêm `danger` ∈ [0,1] = 0.4·độ đầy (24→48 ô) + 0.3·(số khối 3x3/1x5/5x1 không còn chỗ)/3 + DeadRisk, và nhân giá trị giữ chuỗi với `1 - ComboDanger·danger`. So theo cặp (cùng seed):

| so sánh | số ván | mean | chênh TB theo cặp (± SE) | game over trước 300 lượt |
|---|---|---|---|---|
| safe vs safe-danger, lookahead 6×8 | 40 | 275,773 vs 277,413 | +1,640 ± 62,301 | 72% vs 72% |
| combo vs combo-danger, không lookahead | 200 | 61,585 vs 63,737 | +2,152 ± 3,244 | 96% vs 94% |
| safe vs safe-danger, không lookahead | 200 | 69,262 vs 68,048 | −1,214 ± 2,880 | 99% vs 98% |

Kết luận: không có khác biệt đo được. Lý do: các trọng số sống sót (DeadRisk, holes, chỗ cho khối lớn, và với lookahead là phạt game over trong các bộ khối mẫu) đã lớn hơn nhiều so với thưởng giữ chuỗi, nên bot vốn đã tự bỏ chuỗi khi bàn chật (khoảng 1 lần vỡ chuỗi / 100 nước). Bản có danger bỏ chuỗi nhiều hơn một chút (0.40 vs 0.30 lần /100 nước với lookahead), sống thêm vài lượt nhưng điểm mỗi lượt thấp hơn, hoà nhau. Tham số để mặc định tắt (`ComboDanger = 0`), preset `safe-danger`, `combo-danger` trong `cmd/selfplay`. Đáng thử lại khi biết luật combo thật của app.

## Vision (`vision/`)

Đọc bàn 8x8 và 3 khối chờ từ một ảnh chụp, không phụ thuộc độ phân giải:

1. Màu nền = màu xuất hiện nhiều nhất.
2. Bàn = dải hàng dài nhất mà ≥60% pixel khác màu nền, rồi cột tương tự trong dải đó (cho phép hở vài pixel vì viền sáng của khối gần màu nền). Trừ viền 1.8% để ra lưới 8x8.
3. Ô: trung bình màu vùng giữa ô, đo chroma (max−min RGB). Ô trống xám đục, ô có khối đậm sắc → tách 2 nhóm bằng Otsu; nếu 2 nhóm chênh quá ít (bàn toàn trống / toàn đầy) thì dùng ngưỡng tuyệt đối.
4. Khay: dải dưới bàn chia 3 slot. Mỗi slot lấy bounding box pixel khác nền, cỡ ô khay = 0.455 × cỡ ô bàn → số hàng/cột, rồi lấy mẫu tâm từng ô con → hình khối, khớp với bộ khối (khối lạ vẫn dùng được dạng custom).
5. `Result.Calib()` dựng thông số kéo thả (vị trí lưới, tâm 3 slot) cho `control`.

```bash
go run ./block-blast/cmd/solve -img block-blast/vision/testdata/pink_61287.png
```

Test: `testdata/pink_61287.png` (theme hồng) đọc đúng bàn + 3 khối (S dọc, I5 dọc, I4 dọc), cả khi phóng to/thu nhỏ ảnh ~0.66x và ~2x.

Chưa kiểm được, cần thêm ảnh:
- Theme khác ngoài hồng và xanh lá (đã có ảnh test cả hai; theme xanh lá chụp từ WDA trên iPhone thật, 1206x2622): ngưỡng `BgDist` 20 và chroma có thể phải chỉnh.
- Khay có slot trống (đã đặt 1-2 khối) và khối 3x3 / 1x5 ngang trong khay (kiểm tỉ lệ 0.455 và việc chia 3 slot).
- Lúc đang có hiệu ứng combo/clear hoặc khối đang được kéo: nên chờ animation xong mới chụp.
- Ảnh chụp thật từ WDA (độ phân giải gốc), vì ảnh này là bản đã thu nhỏ 588x1280.
- Combo hiện tại không đọc từ ảnh: bot tự đếm khi chơi.

## Tự chơi (`play/`, `cmd/play`)

Mỗi vòng:

1. Chụp màn hình liên tục tới khi vùng bàn + khay đứng yên (hết hiệu ứng xoá line/combo), tối đa `-settle-timeout`.
2. Đọc bàn + khối còn trong khay, so với lần trước để biết khối vừa đặt có rơi đúng ô dự tính không.
3. Giải với các khối còn lại, kéo **một** khối, chờ `-wait`, quay lại bước 1. Kéo từng khối một rồi đọc lại nên nếu khối rơi lệch, bot đi tiếp từ bàn thật.

Khối rơi lệch thì bot thấy nó lệch mấy hàng/cột và tự sửa độ lệch kéo (`-auto-offset`, bật sẵn). Khối không rơi (thả ra ngoài bàn, hoặc kéo không ăn) thì bot dò: đặt khối vào giữa bàn, thử độ lệch dọc 0, -2, -4, +2 ô; dò hết vẫn không rơi thì dừng và gợi ý đổi kiểu kéo (`-drag-mode xctest` dùng lệnh `/wda/pressAndDragWithVelocity` của WDA thay cho W3C actions). Tắt `-auto-offset` thì `-max-mismatch` lần hỏng liên tiếp là dừng. Dừng khi: không còn khối nào đặt được, màn hình không đọc được (hộp thoại game over, quảng cáo), khay trống quá lâu, đủ `-max-moves`, lỗi WDA, hoặc Ctrl+C. Mỗi lần dừng bất thường hay khối rơi sai, ảnh màn hình được lưu vào `debug/`.

```bash
go run ./block-blast/cmd/play -dry-run        # chỉ gợi ý: bạn tự kéo, bot đọc lại và gợi ý tiếp
go run ./block-blast/cmd/play -max-moves 3    # kéo thật 3 khối để xem có trúng không
go run ./block-blast/cmd/play                 # chơi tới khi thua
```

Độ lệch kéo (`-offset-x`, `-offset-y`) tính bằng số ô bàn: tâm khối = ngón tay + độ lệch, Y âm là khối nằm phía trên ngón tay. Chưa đo trên máy thật nên mặc định 0. Độ lệch và thời gian kéo cuối cùng được ghi vào `calib.json` (không commit), lần sau tự đọc lại; cờ truyền trên dòng lệnh thắng file.

Test (`play/play_test.go`) dùng điện thoại giả vẽ ảnh giống bố cục game và xử lý kéo thả như game: chơi đúng, tự sửa độ lệch sai 1 ô, kéo không ăn, game over, màn hình lạ, dry-run, Ctrl+C, lỗi WDA.

## Control

- Phần nói chuyện với iPhone (chụp màn hình, kéo thả qua WebDriverAgent) nằm ở `shared/wda`, dùng chung cho mọi bot.
- `block-blast/control`: hình học riêng của Block Blast. `Calib` lưu vị trí bàn, cỡ ô, tâm 3 slot và `DragOffset` (game vẽ khối đang kéo cao hơn ngón tay). `DropFinger` tính chỗ thả ngón tay, `OffsetFromObservation` đo `DragOffset` từ một lần kéo thử.
- Cách dựng WebDriverAgent và chạy trên Mac/Linux: xem [docs/ios-setup.md](../docs/ios-setup.md).
- Nếu không có Mac: iPhone không cho app khác điều khiển cảm ứng, chỉ làm được chế độ gợi ý (gửi ảnh, bot trả nước đi).
