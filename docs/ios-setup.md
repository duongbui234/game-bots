# Cài và sử dụng bot Block Blast trên Mac

Bot hiện chạy được mô phỏng và gợi ý cách đặt khối từ ảnh PNG. Khi kết nối iPhone qua USB, WebDriverAgent (WDA) cho phép Mac chụp màn hình và thử thao tác kéo. Repo chưa có vòng lặp tự chơi trên iPhone, nên bạn tự đặt khối theo gợi ý.

**Tình trạng máy này**

- **Cần cài Xcode.** Máy hiện chỉ có Xcode Command Line Tools. Nếu bạn muốn bot chụp ảnh trực tiếp từ iPhone qua USB, bắt đầu ở [mục 2](#2-cài-xcode-và-chạy-webdriveragent-trên-iphone).
- **Đã có Go và công cụ USB.** Repo nằm tại `/Users/ddevtk/code/game-bots`. Bạn có thể chạy mô phỏng hoặc giải ảnh PNG ngay ở mục 1.

## 1. Chạy thử ngay trên Mac này

Chạy các lệnh sau trong Terminal. Lệnh `solve` dùng ảnh mẫu có sẵn trong repo. Lệnh `selfplay` chạy ba ván mô phỏng, tối đa 20 lượt mỗi ván.

```bash
cd /Users/ddevtk/code/game-bots
go test ./...
go run ./block-blast/cmd/solve -img block-blast/vision/testdata/pink_61287.png
go run ./block-blast/cmd/selfplay -games 3 -max 20 -presets safe
```

Nếu chỉ muốn gợi ý cho ván đang chơi, đưa ảnh chụp màn hình iPhone dạng PNG vào thư mục repo với tên `screen.png`, rồi dùng lệnh `solve` ở mục 4. Bạn có thể bỏ qua mục 2 và 3.

## 2. Cài Xcode và chạy WebDriverAgent trên iPhone

1. Trên Mac, mở **App Store**, tìm **Xcode** của Apple rồi bấm **Get → Install**. Khi tải xong, mở Xcode từ **Applications**, chấp nhận điều khoản và tải thành phần iOS nếu được hỏi. Vào **Xcode → Settings → Locations**, chọn bản Xcode vừa cài trong **Command Line Tools**. Mở Terminal và chạy `xcodebuild -version`. Khi lệnh in ra phiên bản Xcode, tiếp tục bước 2. [Hướng dẫn của Apple](https://developer.apple.com/documentation/xcode/configuring-command-line-tools-settings)
2. Đăng nhập Apple Account trong **Xcode → Settings → Accounts**. Tài khoản miễn phí dùng được với **Personal Team**. Hồ sơ cấp phép của Personal Team hết hạn sau 7 ngày. Khi hết hạn, chạy **Product → Test** để ký và cài lại WDA. [Thông tin về Personal Team](https://developer.apple.com/help/account/basics/about-your-developer-account/)
3. Mở khóa iPhone, cắm cáp USB và chọn **Tin cậy** nếu được hỏi. Sau khi Xcode bắt đầu ghép nối, trên iPhone vào **Settings → Privacy & Security → Developer Mode**. Bật chế độ này, khởi động lại và xác nhận trên iPhone. [Hướng dẫn bật Developer Mode](https://developer.apple.com/documentation/xcode/enabling-developer-mode-on-a-device/)
4. Tải WDA vào thư mục cạnh repo và mở project bằng Xcode.

   ```bash
   cd /Users/ddevtk/code
   git clone https://github.com/appium/WebDriverAgent.git
   open WebDriverAgent/WebDriverAgent.xcodeproj
   ```
5. Trong project WDA, chọn target **WebDriverAgentRunner → Signing & Capabilities**. Bật **Automatically manage signing** và chọn team của bạn. Nếu Xcode báo trùng bundle identifier, đổi sang một mã riêng, ví dụ `com.tenban.WebDriverAgentRunner`. [Hướng dẫn ký WDA của Appium](https://appium.github.io/appium-xcuitest-driver/12.17/getting-started/provisioning-profile/full-manual-config/)
6. Chọn scheme **WebDriverAgentRunner**, chọn iPhone đã cắm làm đích rồi chạy **Product → Test** (`⌘U`). Nếu iPhone báo chưa tin cậy nhà phát triển, vào **Settings → General → VPN & Device Management**, tin cậy tài khoản dùng để ký rồi chạy **Test** lại. Giữ phiên test chạy trong lúc sử dụng bot. [Hướng dẫn chạy WDA của Appium](https://appium.github.io/appium-xcuitest-driver/v11/guides/run-preinstalled-wda/)

## 3. Kết nối bot với iPhone qua USB

Mở một cửa sổ Terminal riêng và chạy `idevice_id -l` để kiểm tra iPhone có xuất hiện. Sau đó chuyển tiếp cổng WDA và giữ cửa sổ này chạy.

```bash
iproxy 8100:8100
```

Nếu đang cắm nhiều thiết bị, chọn đúng iPhone bằng `iproxy -u UDID 8100:8100`, thay `UDID` bằng mã thiết bị từ `idevice_id -l`. Nếu thiếu công cụ trên một máy Mac khác đã có Homebrew, cài bằng `brew install go libimobiledevice libusbmuxd`. [Gói `libusbmuxd` của Homebrew](https://formulae.brew.sh/formula/libusbmuxd)

Trong cửa sổ Terminal dùng cho repo, kiểm tra xem bot có chụp được ảnh qua WDA không. Kết quả `ok: ảnh ...` cho biết kết nối hoạt động.

```bash
cd /Users/ddevtk/code/game-bots
go run ./tools/wdactl ping
```

Nếu `ping` báo `connection refused`, kiểm tra Xcode còn chạy test và Terminal còn chạy `iproxy`. Nếu cổng 8100 trên Mac đang được dùng, chạy `iproxy 8101:8100` và thêm `-wda http://localhost:8101` trước `ping` hoặc `shot`. Nếu `idevice_id -l` không hiện thiết bị, mở khóa iPhone, kiểm tra lại cáp và xác nhận **Tin cậy**.

## 4. Chụp ảnh và đặt khối theo gợi ý

Mở Block Blast trên iPhone. Chờ hiệu ứng kết thúc và chụp lúc khay có đủ ba khối. Phần đọc ảnh đã được kiểm tra với ảnh mẫu giao diện hồng. Hãy đối chiếu bàn và các khối bot in ra với màn hình trước khi đặt.

```bash
go run ./tools/wdactl shot screen.png
go run ./block-blast/cmd/solve -img screen.png
```

Đặt các khối theo thứ tự bot in ra. `khối #1`, `#2`, `#3` là ba vị trí ở khay từ trái sang phải. `hàng` và `cột` đếm từ 0, với `(0, 0)` ở góc trên trái bàn. Tọa độ chỉ góc trên trái của hình chữ nhật bao quanh khối, kể cả khi chính ô góc của khối bị khuyết. Ví dụ `khối #1 → hàng 2, cột 0` là đặt khối bên trái với mép trên ở hàng thứ ba và mép trái ở cột đầu tiên. Sau khi khay ra bộ mới, chụp lại và chạy `solve` tiếp.

Nếu ảnh đọc sai, thử chụp lại khi bàn đứng yên và khay hiện đủ. Bạn cũng có thể nhập bàn bằng `-board board.txt` và ba khối bằng `-pieces`. Xem định dạng trong [README của bot](../block-blast/README.md#chạy).

Để thử riêng thao tác kéo qua WDA, dùng `go run ./tools/wdactl drag X1 Y1 X2 Y2`, thay các giá trị bằng tọa độ pixel trên ảnh chụp hiện tại. Hàng và cột solver in ra là chỉ số ô trên bàn. Khi hoàn tất, nhấn `Ctrl+C` ở Terminal chạy `iproxy` và dừng phiên test trong Xcode.

## Chạy từ Linux bằng go-ios

Bạn vẫn cần dùng Xcode trên Mac để ký và cài WDA lên iPhone trước. Sau đó, trên Linux có thể dùng go-ios để chạy runner và chuyển tiếp cổng.

```bash
sudo apt install usbmuxd
npm install -g go-ios
ios list
sudo ios tunnel start
```

Với iOS 17 trở lên, giữ lệnh tunnel chạy ở một Terminal riêng. Trong Terminal khác, chuẩn bị developer image và chạy WDA. Đặt `WDA_RUNNER_ID` thành bundle ID thực tế của runner đã cài, thường có hậu tố `.xctrunner`.

```bash
ios image auto
ios runwda --bundleid="$WDA_RUNNER_ID" \
           --testrunnerbundleid="$WDA_RUNNER_ID" \
           --xctestconfig=WebDriverAgentRunner.xctest
```

Cú pháp flag của `ios runwda` và `ios forward` theo ví dụ phổ biến của go-ios, chưa kiểm trên máy thật: chạy `ios runwda --help` để chắc.

## 2b. Chạy từ Mac

Trên Mac không cần go-ios: Xcode vừa ký vừa chạy WDA, `iproxy` mở cổng 8100.

1. Cài đồ:

   ```bash
   # Xcode cài từ App Store
   brew install go libimobiledevice
   git clone https://github.com/duongbui234/game-bots.git
   ```

2. Ký WDA như mục 1 (target `WebDriverAgentRunner`, team là Apple ID, đổi bundle id nếu trùng).
3. iPhone: cắm cáp, bấm **Tin cậy**, bật Settings → Privacy & Security → **Developer Mode** (máy khởi động lại).
4. Chạy WDA: trong Xcode chọn iPhone làm đích, **Product → Test**, để Xcode chạy suốt. Lần đầu iPhone chặn app runner: vào Settings → General → VPN & Device Management, tin cậy developer, rồi Test lại. Không muốn mở Xcode thì dùng lệnh:

   ```bash
   xcodebuild -project WebDriverAgent.xcodeproj -scheme WebDriverAgentRunner \
     -destination "id=$(idevice_id -l | head -1)" test
   ```

5. Mở cổng ở terminal khác, để nguyên:

   ```bash
   iproxy 8100 8100
   ```

6. Mở Block Blast trên iPhone rồi chạy mục 3 (kiểm tra kết nối) và mục 4 (tự chơi).

Apple ID miễn phí: 7 ngày phải Test lại bước 4 một lần.

## 3. Kiểm tra

```bash
go run ./tools/wdactl ping             # kết nối, kích thước ảnh, thời gian chụp
go run ./tools/wdactl shot screen.png  # lưu ảnh chụp
go run ./tools/wdactl drag 300 2100 600 900   # kéo thử (pixel ảnh chụp)
```

## 4. Tự chơi Block Blast

Chạy từ thư mục repo, khi WDA đang chạy và `iproxy 8100 8100` đang mở, Block Blast đang ở màn chơi (bàn + 3 khối, không có hộp thoại):

```bash
go run ./tools/wdactl shot screen.png
go run ./block-blast/cmd/solve -img screen.png   # đọc đúng bàn + 3 khối chưa?

go run ./block-blast/cmd/play -dry-run           # 1. chỉ gợi ý, không kéo: bạn tự đặt theo gợi ý
go run ./block-blast/cmd/play -max-moves 3       # 2. kéo thật 3 khối, xem khối rơi đúng ô không
go run ./block-blast/cmd/play                    # 3. chơi tới khi thua; Ctrl+C để dừng
```

Nên chạy dry-run trước: nếu gợi ý sai bàn/khối thì phần đọc ảnh chưa hợp theme hoặc độ phân giải của máy, gửi ảnh trong `debug/` hoặc `screen.png` để chỉnh.

Lần đầu chạy thật có thể phải chỉnh:

- **Độ lệch kéo**: game vẽ khối đang kéo cao hơn ngón tay. Khối rơi lệch thì bot tự sửa. Khối không rơi xuống bàn thì bot chuyển sang dò: đặt khối vào giữa bàn và thử lần lượt độ lệch 0, -2, -4, +2 ô cho tới khi khối rơi được. Biết trước thì truyền luôn, ví dụ `-offset-y -2` (khối nằm trên ngón tay 2 ô). Giá trị chỉnh xong được lưu vào `calib.json`.
- **Kéo không ăn** (khối không nhấc lên, dò hết vẫn không được): thử kiểu kéo của XCTest `-drag-mode xctest`, hoặc giữ lâu hơn `-hold 300 -step 30`. Thử riêng một lần kéo: `go run ./tools/wdactl -mode xctest -hold 300 -after after.png drag X1 Y1 X2 Y2` với toạ độ lấy từ dòng `kéo (x,y) -> (x,y) px` trong log của `play`.
- **Đọc ảnh khi hiệu ứng chưa xong**: tăng `-wait 800ms`; nếu nền có chuyển động làm bot chờ mãi, tăng `-stable-diff`.
- Ảnh lúc dừng bất thường, và ảnh trước/sau mỗi lần khối rơi sai (`*-before.png`, `*-after.png`), được lưu trong `debug/`.
Chạy `ios forward 8100 8100` trong Terminal khác rồi kiểm tra bằng `go run ./tools/wdactl ping` từ repo. Cú pháp go-ios có thể thay đổi theo phiên bản. Kiểm tra `ios runwda --help` và `ios forward --help` nếu lệnh báo lỗi.
