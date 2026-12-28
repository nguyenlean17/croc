# Thành viên 4 — Trình quản lý truyền tải chạy nền & Bảng theo dõi (`croc daemon`)

- **Nhánh Git:** `feat/daemon`
- **Phạm vi file được phép sửa/tạo:** `src/daemon/`, `cmd/crocd/`, `src/cli/daemon.go`, + 1 dòng trong `src/cli/cli.go`
- **Lệnh chạy test:** `go test -race ./src/daemon/...`

---

## Prompt để copy-paste cho AI

```text
Bạn là kỹ sư Go làm việc trên bản fork của schollz/croc (v11, module `github.com/schollz/croc/v11`).

QUY TẮC REPO:
- Đọc trước `go.mod`, `src/cli/cli.go`, và các hàm public trong `src/croc/croc.go` (`Options`, `New`, `Send`, `Receive`, `GetFilesInfo`).
- Lưu ý: croc dùng thư viện CLI nội bộ `github.com/schollz/croc/v11/internal/cli` (KHÔNG dùng `urfave/cli`).
- Bỏ qua `~/dotfiles/git-pr` trong `AGENTS.md` (dùng git bình thường).
- PHẠM VI FILE (tránh xung đột trong nhóm 4 người):
  - CHỈ tạo file mới trong `src/daemon/`, `cmd/crocd/`, và `src/cli/daemon.go`.
  - CHỈ thêm 1 dòng trong `src/cli/cli.go` để đăng ký lệnh `daemon`.
  - KHÔNG sửa `src/croc/croc.go`, `src/tcp/tcp.go` hay package khác.
- Chỉ dùng Pure Go. Tận dụng thư viện có sẵn trong `go.mod` (`golang.org/x/term`, `github.com/stretchr/testify`, `src/croc`).

MỤC TIÊU:
Xây dựng tiến trình chạy nền quản lý hàng đợi truyền tải nhiều tác vụ song song, hỗ trợ tạm dừng/tiếp tục, lưu lịch sử và màn hình theo dõi trực tiếp (`crocd` + `croc daemon ...`):
- Khởi chạy / tắt nền: `croc daemon start [--listen 127.0.0.1:9099] [--max-concurrent 2]`, `croc daemon stop`, `croc daemon status`
- Quản lý tác vụ: `croc daemon enqueue send|recv ...`, `croc daemon list`, `croc daemon pause <id>`, `croc daemon resume <id>`, `croc daemon cancel <id>`, `croc daemon history`
- Theo dõi trực tiếp: `croc daemon top`

THIẾT KẾ ĐƠN GIẢN, CHẮC CHẮN (KHÔNG code mock/TODO):
1. **Lưu trạng thái bền vững:** Mỗi tác vụ có trạng thái rõ ràng (`queued`, `running`, `paused`, `completed`, `failed`, `canceled`), lưu vào 1 file `jobs.json` trong thư mục cấu hình người dùng (ghi ra file tạm rồi đổi tên để không hỏng file khi mất điện/tắt ngang). Khi khởi động lại daemon, các tác vụ chưa xong và lịch sử cũ vẫn còn nguyên.
2. **Hàng đợi & bộ điều phối song song:** Cho phép chạy tối đa `--max-concurrent` tác vụ cùng lúc, có mức ưu tiên (`high`, `normal`, `low`). Hỗ trợ tạm dừng (`pause` bằng hủy context và giữ trạng thái `paused`), chạy tiếp (`resume` đưa lại vào hàng đợi để `croc` resume file), và hủy (`cancel`).
3. **Thực thi truyền file thật & lưu lịch sử:** Gọi trực tiếp `src/croc` (tách qua 1 interface nhỏ `Runner` để unit test không phụ thuộc mạng, còn bản chạy thật gọi `croc.New` + `Send`/`Receive`). Khi xong lưu lại lịch sử gồm: thời gian, danh sách file, dung lượng, SHA-256, thời lượng và trạng thái.
4. **API cục bộ đơn giản & an toàn:** Mở HTTP JSON API trên `127.0.0.1` (chạy đồng nhất trên Windows/macOS/Linux), bảo vệ bằng 1 token ngẫu nhiên lưu trong file cấu hình quyền chỉ đọc cho chủ sở hữu (`0600`).
5. **Màn hình theo dõi trực tiếp (`croc daemon top`):** Tự động gọi API cập nhật mỗi 500ms để hiển thị danh sách tác vụ, trạng thái, tiến độ, tốc độ, và hỗ trợ phím tắt trực tiếp: lên/xuống chọn tác vụ, `p` tạm dừng/chạy tiếp, `x` hủy, `q` thoát.

LÀM THEO 3 GIAI ĐOẠN (mỗi giai đoạn chạy test pass rồi dừng chờ tôi xác nhận):
- Giai đoạn 1: Cài đặt lưu trữ `jobs.json` an toàn (`store.go`) và bộ lập lịch hàng đợi ưu tiên + pause/resume/cancel (`scheduler.go`). Viết unit test đồng thời (`go test -race ./src/daemon/...`) kiểm tra thứ tự ưu tiên, giới hạn số luồng chạy song song, pause/resume và khôi phục trạng thái sau khi khởi động lại.
- Giai đoạn 2: Cài đặt HTTP JSON API có kiểm tra token (`api.go`), runner gọi `src/croc` thật + tính SHA-256 lưu lịch sử (`runner.go`), và viết integration test chạy nhiều tác vụ qua API (gồm cả 1 bài test truyền file thật qua local relay của `croc`). Chạy `go test -race ./src/daemon/...`.
- Giai đoạn 3: Cài đặt `cmd/crocd/main.go`, giao diện `croc daemon top` (`tui.go`), đầy đủ lệnh CLI trong `src/cli/daemon.go` + 1 dòng vào `src/cli/cli.go`, và viết `src/daemon/README.md` hướng dẫn demo từng bước.

Bắt đầu Giai đoạn 1 ngay bây giờ.
```

---

## Gợi ý trả lời khi vấn đáp
> "`croc` gốc mỗi lần chạy là 1 lệnh riêng lẻ, đóng cửa sổ terminal là đứt. Phần em xây thêm dịch vụ chạy nền (`crocd`) quản lý hàng đợi nhiều phiên gửi/nhận cùng lúc, cho phép tạm dừng/tiếp tục/hủy, lưu trạng thái bền vững + lịch sử có mã kiểm tra SHA-256, và điều khiển trực tiếp qua màn hình `croc daemon top`."

## Lệnh kiểm tra & đẩy code nhanh
```bash
git checkout feat/daemon
go test -race ./src/daemon/...
go build .
go build ./cmd/crocd
git diff --name-only origin/main
git add src/daemon/ cmd/crocd/ src/cli/daemon.go src/cli/cli.go
git commit -m "feat(daemon): add background transfer daemon, queue, and top TUI"
git push origin feat/daemon
```
