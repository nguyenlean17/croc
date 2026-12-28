# Thành viên 2 — Đồng bộ thư mục & chỉ gửi phần thay đổi (`croc sync`)

- **Nhánh Git:** `feat/sync`
- **Phạm vi file được phép sửa/tạo:** `src/syncengine/`, `src/cli/sync.go`, + 1 dòng trong `src/cli/cli.go`
- **Lệnh chạy test:** `go test -race ./src/syncengine/...`

---

## Prompt để copy-paste cho AI

```text
Bạn là kỹ sư Go làm việc trên bản fork của schollz/croc (v11, module `github.com/schollz/croc/v11`).

QUY TẮC REPO:
- Đọc trước `go.mod`, `src/cli/cli.go`, `src/pakekey/`, `src/crypt/`, `src/comm/`, `src/codephrase/`.
- Lưu ý: croc dùng thư viện CLI nội bộ `github.com/schollz/croc/v11/internal/cli` (KHÔNG dùng `urfave/cli`).
- Bỏ qua `~/dotfiles/git-pr` trong `AGENTS.md` (dùng git bình thường).
- PHẠM VI FILE (tránh xung đột trong nhóm 4 người):
  - CHỈ tạo file mới trong `src/syncengine/` và `src/cli/sync.go`.
  - CHỈ thêm 1 dòng trong `src/cli/cli.go` để đăng ký lệnh `sync`.
  - KHÔNG sửa `src/croc/croc.go`, `src/tcp/tcp.go` hay package khác.
- Chỉ dùng Pure Go. Tận dụng thư viện có sẵn trong `go.mod` (`src/pakekey`, `src/crypt`, `src/comm`, `encoding/json`, `crypto/sha256`, `github.com/stretchr/testify`).

MỤC TIÊU:
Xây dựng tính năng đồng bộ thư mục 1 chiều (từ máy nguồn sang máy đích) có mã hóa đầu cuối, chỉ truyền phần dữ liệu thay đổi và hỗ trợ tự đồng bộ liên tục (`croc sync`):
- Máy nguồn: `croc sync send [--code ...] [--listen :port] [--watch] [--delete] <dir>`
- Máy đích: `croc sync recv [--addr host:port] [--watch] <dir> [code]`

THIẾT KẾ ĐƠN GIẢN, CHẮC CHẮN (KHÔNG code mock/TODO):
1. **So sánh danh sách file:** Quét thư mục thành danh sách `(đường dẫn tương đối, kích thước, thời gian sửa, SHA-256)`. File nào đã giống hệt ở máy đích thì bỏ qua hoàn toàn; nếu bật `--delete` thì xóa file không còn ở máy nguồn.
2. **Chỉ gửi phần thay đổi (Delta Sync kiểu rsync):**
   - Với file đã có ở máy đích nhưng bị sửa nội dung: chia file thành các khối (block 64 KiB) và dùng **rolling checksum (Adler-32) + SHA-256 từng khối** để tìm những khối trùng nhau (kể cả khi nội dung bị dịch vị trí do chèn/xóa byte).
   - Máy nguồn CHỈ gửi những đoạn byte mới/thay đổi + lệnh ghép từ khối cũ có sẵn ở máy đích. Máy đích dựng ra file tạm rồi đổi tên nguyên tử (atomic rename) và kiểm tra lại SHA-256 toàn file.
3. **Kênh truyền mã hóa:** Xác thực PAKE (`src/pakekey`) và mã hóa toàn bộ phiên bằng AES-GCM (`src/crypt`).
4. **Chế độ theo dõi tự động (`--watch`):** Quét định kỳ nhẹ (ví dụ mỗi 1 giây, gom thay đổi sau khi file ngừng sửa) để tự động đồng bộ tiếp mỗi khi có file mới/sửa/xóa mà không cần chạy lại lệnh. In rõ số byte tiết kiệm được (`đã gửi X KB / Y MB`).

LÀM THEO 3 GIAI ĐOẠN (mỗi giai đoạn chạy test pass rồi dừng chờ tôi xác nhận):
- Giai đoạn 1: Cài đặt thuật toán delta sync (tính chữ ký khối Adler-32 + SHA-256, tạo bản vá delta, áp dụng bản vá vào file tạm + rename). Viết unit test chứng minh sửa 1% hoặc chèn thêm 1 KB vào đầu file 10 MB chỉ phải truyền <5% dung lượng. Chạy `go test -race ./src/syncengine/...`.
- Giai đoạn 2: Cài đặt quét thư mục, phiên đồng bộ mã hóa PAKE + AES-GCM, tùy chọn `--delete` và chế độ `--watch`. Viết integration test dùng `t.TempDir()` kiểm tra: đồng bộ lần đầu, sửa 1 phần file lớn, thêm/xóa file, và chế độ `--watch`. Chạy `go test -race ./src/syncengine/...`.
- Giai đoạn 3: Gắn lệnh `croc sync send` và `croc sync recv` vào `src/cli/sync.go` + 1 dòng trong `src/cli/cli.go`, viết test đo dung lượng truyền khi sửa 1% file 20 MB, và viết `src/syncengine/README.md` hướng dẫn demo.

Bắt đầu Giai đoạn 1 ngay bây giờ.
```

---

## Gợi ý trả lời khi vấn đáp
> "`croc` gốc chỉ gửi 1 lần, đổi 1 byte là gửi lại cả file. Phần em làm là đồng bộ thư mục mã hóa đầu cuối kiểu `rsync`: so sánh file, chia khối dùng rolling checksum để chỉ truyền phần byte thay đổi (kể cả khi chèn dữ liệu làm lệch vị trí), và có `--watch` tự đồng bộ khi file đổi."

## Lệnh kiểm tra & đẩy code nhanh
```bash
git checkout feat/sync
go test -race ./src/syncengine/...
go build .
git diff --name-only origin/main
git add src/syncengine/ src/cli/sync.go src/cli/cli.go
git commit -m "feat(sync): add encrypted folder delta sync and watch mode"
git push origin feat/sync
```
