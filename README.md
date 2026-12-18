# game-bots

Các bot tự chơi game trên điện thoại, viết bằng Go. Mỗi game một thư mục, phần điều khiển điện thoại dùng chung.

## Bot

| Bot | Trạng thái |
|---|---|
| [block-blast](block-blast/README.md) | Solver + simulator + self-play (TB ~280k điểm/ván trong mô phỏng), đọc ảnh chụp (theme hồng), vòng tự chơi `cmd/play` (đã test với điện thoại giả, chưa chạy trên iPhone thật). |

## Cấu trúc

```
block-blast/     bot Block Blast (engine, solver, sim, vision, control, play, cmd/)
shared/wda/      client WebDriverAgent cho iPhone: chụp màn hình, kéo thả (W3C touch actions)
tools/wdactl/    CLI kiểm tra kết nối WDA: ping, shot, drag
docs/            hướng dẫn dựng WDA, chạy trên Mac hoặc Linux (go-ios), tự chơi
```

Một Go module duy nhất (`github.com/duongbui234/game-bots`), bot mới import `shared/...` trực tiếp.

## Bắt đầu

```bash
go test ./...
go run ./block-blast/cmd/selfplay -games 20 -max 200
```

Điều khiển iPhone (Linux hoặc Mac): [docs/ios-setup.md](docs/ios-setup.md).

## Thêm bot mới

1. Tạo thư mục `<tên-game>/` với `engine` (luật), `solver`, `cmd/`.
2. Dùng `shared/wda` cho chụp màn hình và chạm/kéo. Phần hình học riêng của game (vị trí lưới, offset) để trong thư mục game.
3. Thêm một dòng vào bảng Bot ở trên.
