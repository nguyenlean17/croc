# Thành viên 3 — Duyệt & Mở thư mục từ xa mã hóa (`croc remote`)

- **Nhánh Git:** `feat/remotefs`
- **Phạm vi file được phép sửa/tạo:** `src/remotefs/`, `src/cli/remotefs.go`, + 1 dòng trong `src/cli/cli.go`
- **Lệnh chạy test:** `go test -race ./src/remotefs/...`

---

## Prompt để copy-paste cho AI

```text
Bạn là kỹ sư Go làm việc trên bản fork của schollz/croc (v11, module `github.com/schollz/croc/v11`).

QUY TẮC REPO:
- Đọc trước `go.mod`, `src/cli/cli.go`, `src/pakekey/`, `src/crypt/`, `src/comm/`, `src/codephrase/`.
- Lưu ý: croc dùng thư viện CLI nội bộ `github.com/schollz/croc/v11/internal/cli` (KHÔNG dùng `urfave/cli`).
- Bỏ qua `~/dotfiles/git-pr` trong `AGENTS.md` (dùng git bình thường).
- PHẠM VI FILE (tránh xung đột trong nhóm 4 người):
  - CHỈ tạo file mới trong `src/remotefs/` và `src/cli/remotefs.go`.
  - CHỈ thêm 1 dòng trong `src/cli/cli.go` để đăng ký lệnh `remote`.
  - KHÔNG sửa `src/croc/croc.go`, `src/tcp/tcp.go` hay package khác.
- Chỉ dùng Pure Go (KHÔNG dùng CGo, KHÔNG cần cài driver FUSE). Lưu ý `golang.org/x/net/webdav`, `golang.org/x/term`, và `github.com/stretchr/testify` ĐÃ CÓ SẴN trong `go.mod`.

MỤC TIÊU:
Cho phép máy gửi chia sẻ cả một thư mục ở chế độ chỉ đọc mà KHÔNG phải đẩy trước toàn bộ file; máy nhận có thể duyệt chọn tải từng file hoặc gắn thành ổ đĩa cục bộ để mở xem trực tiếp (`croc remote`):
- Máy chia sẻ: `croc remote share [--code ...] [--listen :port] <dir>`
- Máy nhận duyệt & chọn tải: `croc remote browse [--addr host:port] [--out dir] [code]`
- Máy nhận gắn ổ đĩa cục bộ (WebDAV): `croc remote mount [--addr host:port] [--mount-listen 127.0.0.1:8080] [code]`

THIẾT KẾ ĐƠN GIẢN, CHẮC CHẮN (KHÔNG code mock/TODO):
1. **Giao thức đọc file từ xa mã hóa:** Sau khi xác thực PAKE (`src/pakekey`) và mã hóa AES-GCM (`src/crypt`), hỗ trợ 4 thao tác gọn nhẹ dùng JSON + dữ liệu thô:
   - `ListDir(path)`: liệt kê file/thư mục con (tên, kích thước, là thư mục hay file, thời gian sửa).
   - `Stat(path)`: lấy thông tin 1 đường dẫn.
   - `ReadAt(path, offset, length)`: đọc đúng đoạn byte cần thiết (tối đa 256 KiB/lần).
   - `HashFile(path)`: lấy SHA-256 để xác minh sau khi tải xong.
2. **Bảo mật đường dẫn:** Máy chia sẻ bắt buộc kiểm tra đường dẫn chặt chẽ — chặn mọi đường dẫn chứa `..` hoặc symlink trỏ ra ngoài thư mục được chia sẻ.
3. **Trình duyệt chọn tải (`browse`):** Giao diện terminal đơn giản, trực quan: lên/xuống chọn file, `Enter` mở thư mục, `Backspace` quay lại, `Space` đánh dấu file cần tải, `d` tải các file đã chọn về `--out` (có kiểm tra SHA-256).
4. **Gắn ổ đĩa WebDAV chỉ đọc (`mount`):** Dùng `golang.org/x/net/webdav` tạo server WebDAV cục bộ tại `127.0.0.1:8080` nối thẳng vào `ListDir`/`Stat`/`ReadAt` ở trên, để người dùng mở trực tiếp bằng File Explorer (Windows), Finder (macOS) hoặc trình quản lý file (Linux) mà chỉ tải đúng đoạn file khi mở xem.

LÀM THEO 3 GIAI ĐOẠN (mỗi giai đoạn chạy test pass rồi dừng chờ tôi xác nhận):
- Giai đoạn 1: Cài đặt server/client giao thức `ListDir`, `Stat`, `ReadAt`, `HashFile` qua PAKE + AES-GCM và lớp chặn vượt thư mục gốc. Viết unit test gồm cả test chặn path-traversal (`../`) và symlink thoát ra ngoài. Chạy `go test -race ./src/remotefs/...`.
- Giai đoạn 2: Cài đặt adapter WebDAV chỉ đọc (`webdav.go`), hàm tải file chọn lọc có kiểm tra SHA-256, và trình duyệt TUI (`tui.go`, tách logic điều hướng riêng để unit test được). Viết integration test đọc 1 đoạn nhỏ của file qua HTTP Range trên WebDAV (chứng minh không tải cả file) và test tải chọn lọc. Chạy `go test -race ./src/remotefs/...`.
- Giai đoạn 3: Nối 3 lệnh `croc remote share`, `croc remote browse`, `croc remote mount` vào `src/cli/remotefs.go` + 1 dòng trong `src/cli/cli.go`, và viết `src/remotefs/README.md` hướng dẫn demo (kèm lệnh mount trên Windows/macOS/Linux).

Bắt đầu Giai đoạn 1 ngay bây giờ.
```

---

## Gợi ý trả lời khi vấn đáp
> "`croc` gốc bắt người nhận tải hết hoặc hủy hết. Phần em làm mở một giao thức đọc file từ xa có mã hóa và khóa thư mục an toàn, giúp người nhận duyệt cây thư mục chọn tải riêng từng file hoặc gắn thành ổ đĩa WebDAV cục bộ để xem trực tiếp mà không phải tải cả thư mục nặng."

## Lệnh kiểm tra & đẩy code nhanh
```bash
git checkout feat/remotefs
go test -race ./src/remotefs/...
go build .
git diff --name-only origin/main
git add src/remotefs/ src/cli/remotefs.go src/cli/cli.go
git commit -m "feat(remotefs): add encrypted remote browse and WebDAV mount"
git push origin feat/remotefs
```
