# Dựng WebDriverAgent cho iPhone (Linux hoặc Mac)

Mọi bot iOS trong repo nói chuyện với điện thoại qua **WebDriverAgent (WDA)**: một app test chạy trên iPhone, mở HTTP API để chụp màn hình và giả lập chạm/kéo. Code dùng chung ở `shared/wda`, chỉ cần một URL (mặc định `http://localhost:8100`), nên chạy từ Linux hay Mac như nhau.

## 1. Build và ký WDA (cần Mac, một lần)

Cách chính thống để ký app lên iPhone là Xcode, nên bước này cần Mac.

1. Clone `appium/WebDriverAgent`, mở `WebDriverAgent.xcodeproj` bằng Xcode.
2. Target `WebDriverAgentRunner` → Signing & Capabilities: chọn team là Apple ID của bạn. Nếu báo trùng bundle id thì đổi thành tên riêng, ví dụ `com.<tên>.WebDriverAgentRunner`.
3. Cắm iPhone, chọn iPhone làm đích, chạy Product → Test (hoặc `xcodebuild build-for-testing`). App runner được cài lên máy.
4. Trên iPhone: Settings → General → VPN & Device Management → tin cậy developer. Bật Settings → Privacy & Security → Developer Mode.

Apple ID miễn phí: chứng chỉ hết hạn sau **7 ngày**, khi đó build lại bước 3.

## 2a. Chạy từ Linux bằng go-ios

```bash
sudo apt install usbmuxd     # daemon USB cho iOS
npm install -g go-ios        # hoặc build go-ios từ source (github.com/danielpaulus/go-ios)
ios list                     # thấy iPhone là ok (bấm "Tin cậy" trên máy lần đầu)
sudo ios tunnel start        # iOS 17+ bắt buộc; để chạy nền
ios image auto               # mount developer image
ios runwda --bundleid=<bundle id runner>.xctrunner \
           --testrunnerbundleid=<bundle id runner>.xctrunner \
           --xctestconfig=WebDriverAgentRunner.xctest
ios forward 8100 8100        # WDA -> localhost:8100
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

6. Mở Block Blast trên iPhone rồi chạy mục 3. Thêm bước đọc màn hình và in nước đi:

   ```bash
   go run ./block-blast/cmd/solve -img screen.png
   ```

Apple ID miễn phí: 7 ngày phải Test lại bước 4 một lần.

## 3. Kiểm tra

```bash
go run ./tools/wdactl ping             # kết nối, kích thước ảnh, thời gian chụp
go run ./tools/wdactl shot screen.png  # lưu ảnh chụp
go run ./tools/wdactl drag 300 2100 600 900   # kéo thử (pixel ảnh chụp)
```
