# croc daemon

`crocd` quản lý các phiên gửi và nhận khi bạn đóng terminal. `croc daemon` điều khiển dịch vụ qua HTTP trên máy cục bộ.

## 1. Biên dịch

Chạy từ thư mục gốc của repo trong PowerShell. Đặt hai chương trình trong cùng một thư mục.

```powershell
go build -o croc.exe .
go build -o crocd.exe ./cmd/crocd
.\croc.exe daemon --help
```

Trên Linux và macOS, dùng `go build -o croc .` và `go build -o crocd ./cmd/crocd`. Thay `.\croc.exe` bằng `./croc` trong các ví dụ.

## 2. Demo trên một máy

**Terminal 1** — Khởi động relay thử nghiệm, giữ cửa sổ này mở đến cuối demo.

```powershell
.\croc.exe relay --host 127.0.0.1 --ports 19280,19281
```

**Terminal 2** — Chọn một thư mục cấu hình riêng để demo. Khi dùng terminal mới, đặt lại cùng biến `CROC_DAEMON_DIR` để kết nối đúng daemon.

```powershell
$env:CROC_DAEMON_DIR = Join-Path $env:TEMP "croc-demo-state"
.\croc.exe daemon start --listen 127.0.0.1:9099 --max-concurrent 2 --relay 127.0.0.1:19280
.\croc.exe daemon status
$demo = Join-Path $env:TEMP ([guid]::NewGuid().ToString())
$dest = Join-Path $demo "received"
New-Item -ItemType Directory -Path $dest -Force
$file = Join-Path $demo "payload.bin"
$data = [byte[]]::new(33554432)
[Random]::new().NextBytes($data)
[IO.File]::WriteAllBytes($file, $data)
.\croc.exe daemon enqueue send --priority high $file
.\croc.exe daemon list
```

Lệnh gửi in ID tác vụ và mã nhận. Chỉ chia sẻ mã với người nhận. Nhập mã vừa in khi chạy các lệnh sau.

```powershell
$code = Read-Host "Ma nhan"
.\croc.exe daemon enqueue recv --out $dest $code
.\croc.exe daemon top
```

Nhấn `q` để thoát màn hình. Khi hai tác vụ đều ở trạng thái `completed`, kiểm tra lịch sử và đối chiếu SHA-256.

```powershell
.\croc.exe daemon history
(Get-FileHash $file).Hash -eq (Get-FileHash (Join-Path $dest "payload.bin")).Hash
```

Kết quả mong đợi là `True`. Demo cần ít nhất hai vị trí chạy song song vì cả hai đầu đều dùng cùng một hàng đợi. Truyền nội bộ có thể hoàn tất trong vài giây.

## 3. Tạm dừng, tiếp tục và hủy

Tạo một tác vụ gửi mới, chưa mở bên nhận. Sao chép ID đầy đủ từ dòng `Queued` hoặc `list`.

```powershell
.\croc.exe daemon enqueue send --priority low $file
$id = Read-Host "ID tac vu"
.\croc.exe daemon pause $id
.\croc.exe daemon list
.\croc.exe daemon stop
.\croc.exe daemon start --relay 127.0.0.1:19280
.\croc.exe daemon list
.\croc.exe daemon resume $id
.\croc.exe daemon cancel $id
.\croc.exe daemon history
.\croc.exe daemon stop
```

Tác vụ đã tạm dừng vẫn ở trạng thái `paused` sau khi khởi động lại. Tác vụ đang chạy khi daemon dừng được xếp hàng lại. Dừng relay bằng Ctrl+C ở terminal 1 khi kết thúc. Dùng `Remove-Item Env:CROC_DAEMON_DIR` để trở về cấu hình mặc định trong terminal 2.

`resume` tạo phiên truyền mới với cùng mã. Nếu đối tác đã ngắt, cần kết nối lại ở phía đó. Khi nhận, mặc định croc giữ file hiện có và đổi tên file mới nếu cần. Chỉ dùng `enqueue recv --overwrite --out THU_MUC MA` khi chấp nhận ghi đè hoặc tiếp tục file dở trong thư mục đó.

## 4. Theo dõi và cấu hình

| Phím trong `top` | Thao tác |
| --- | --- |
| ↑ / ↓ hoặc k / j | Chọn tác vụ |
| p | Tạm dừng hoặc xếp hàng lại |
| x | Hủy tác vụ đã chọn |
| q hoặc Ctrl+C | Thoát bảng theo dõi, giữ daemon chạy |

`top` cập nhật mỗi 500 ms. Tiến độ và tốc độ đang chạy lấy từ thanh tiến độ của croc trong từng tiến trình con. Với nhiều file, tỷ lệ có thể là của file hiện tại. Dấu `-` nghĩa là chưa có tốc độ. Tốc độ hoàn thành là trung bình theo thời gian chạy. Khi chuyển hướng đầu ra hoặc không có terminal tương tác, `top` in một ảnh chụp trạng thái rồi thoát.

- API mặc định dùng `127.0.0.1:9099`. Với `--listen 127.0.0.1:0`, hệ điều hành chọn cổng trống. CLI tự đọc địa chỉ và token từ thư mục cấu hình.
- Mặc định chạy tối đa 2 tác vụ. Ưu tiên `high`, `normal`, `low` áp dụng khi có chỗ trống. Tác vụ cùng mức chạy theo thứ tự thêm.
- Hai máy khác nhau cần cùng relay có thể truy cập từ cả hai máy. Nếu bỏ `--relay`, daemon dùng `CROC_RELAY` hoặc relay mặc định của croc. Có thể truyền mật khẩu relay bằng `CROC_PASS` lúc khởi động. API điều khiển luôn chỉ nghe trên loopback.
- Thư mục mặc định là `os.UserConfigDir()/croc/daemon`, trên Windows là `%APPDATA%\croc\daemon`. File `jobs.json` chứa mã của tác vụ chưa xong. Không chia sẻ file này hoặc `token`. Mã được xóa khỏi tác vụ khi hoàn thành, thất bại hoặc bị hủy.
- `crocd` có thể chạy trực tiếp ở foreground để chẩn đoán. Dừng bằng Ctrl+C hoặc `croc daemon stop`. Mỗi thư mục cấu hình chỉ cho phép một daemon.
- Đặt cờ trước tên file hoặc mã nhận. Dùng `croc daemon enqueue send --help` và `croc daemon enqueue recv --help` để xem tùy chọn.

## 5. Kiểm thử

```powershell
go test -race ./src/daemon/... ./cmd/crocd
go vet ./src/daemon/... ./cmd/crocd ./src/cli
```

Trên Windows, `-race` cần GCC tương thích trong PATH. Test truyền file khởi động relay riêng trên loopback và kiểm tra cả dữ liệu nhận lẫn lịch sử trên đĩa.
