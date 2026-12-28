# Checklist trước khi tạo Pull Request (PR)

Trước khi mở PR vào `nguyenlean17/croc` (`main`), hãy chạy lần lượt các lệnh sau trong terminal tại thư mục gốc `croc`:

## 1. Kiểm tra không đụng nhầm file của người khác

```bash
git diff --name-only origin/main
```

Kết quả **CHỈ ĐƯỢC PHÉP** chứa:
- Thư mục tính năng của bạn (`src/swarm/`, `src/syncengine/`, `src/remotefs/`, hoặc `src/daemon/` + `cmd/crocd/`)
- File CLI của bạn (`src/cli/<tên>.go`)
- `src/cli/cli.go` (chỉ thêm 1 dòng đăng ký lệnh)
- (Nếu có) `go.mod` / `go.sum` khi thật sự cần thêm thư viện thuần Go

Nếu thấy `src/croc/croc.go` hoặc `src/tcp/tcp.go` xuất hiện trong danh sách, **không mở PR** — hãy nhờ AI hoàn tác thay đổi ở file đó trước.

## 2. Kiểm tra test & build

```bash
# Thay <pkg> bằng swarm / syncengine / remotefs / daemon
go test -race ./src/<pkg>/...

# Kiểm tra biên dịch toàn bộ project
go build .
```

*(Riêng Thành viên 4 chạy thêm `go build ./cmd/crocd`)*

## 3. Kiểm tra tài liệu demo

- Đã có file `src/<pkg>/README.md` ghi rõ các lệnh chạy demo từng bước.
- Đã tự chạy thử demo thực tế trên máy ít nhất 1 lần.
- Đã đọc phần **"Gợi ý trả lời khi vấn đáp"** trong file prompt của mình để nắm rõ nguyên lý hoạt động.

## 4. Tạo Pull Request đúng đích

- Base repository: **`nguyenlean17/croc`** (`main`) — **KHÔNG** trỏ về `schollz/croc`.
- Compare branch: nhánh `feat/...` của bạn.
