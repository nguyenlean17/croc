# Thành viên 1 — Gửi file 1-tới-N dạng P2P (`croc swarm`)

- **Nhánh Git:** `feat/swarm`
- **Phạm vi file được phép sửa/tạo:** `src/swarm/`, `src/cli/swarm.go`, + 1 dòng trong `src/cli/cli.go`
- **Lệnh chạy test:** `go test -race ./src/swarm/...`

---

## Prompt để copy-paste cho AI

```text
Bạn là kỹ sư Go làm việc trên bản fork của schollz/croc (v11, module `github.com/schollz/croc/v11`).

QUY TẮC REPO:
- Đọc trước `go.mod`, `src/cli/cli.go`, `src/pakekey/`, `src/crypt/`, `src/comm/`, `src/codephrase/`.
- Lưu ý: croc dùng thư viện CLI nội bộ `github.com/schollz/croc/v11/internal/cli` (KHÔNG dùng `urfave/cli`).
- Bỏ qua `~/dotfiles/git-pr` trong `AGENTS.md` (dùng git bình thường).
- PHẠM VI FILE (tránh xung đột trong nhóm 4 người):
  - CHỈ tạo file mới trong `src/swarm/` và `src/cli/swarm.go`.
  - CHỈ thêm 1 dòng trong `src/cli/cli.go` để đăng ký lệnh `swarm`.
  - KHÔNG sửa `src/croc/croc.go`, `src/tcp/tcp.go` hay package khác.
- Chỉ dùng Pure Go, không thêm thư viện ngoài nếu chưa thật cần (dùng sẵn `src/pakekey`, `src/crypt`, `src/comm`, `encoding/json`, `crypto/sha256`, `github.com/stretchr/testify`).

MỤC TIÊU:
Xây dựng tính năng gửi 1 file cho nhiều máy nhận cùng lúc theo kiểu P2P có mã hóa đầu cuối (`croc swarm`):
- Máy gửi: `croc swarm seed [--code ...] [--listen :port] [--piece-size 262144] <file>`
- Máy nhận: `croc swarm join [--seeder host:port] [--out dir] [code]`

THIẾT KẾ ĐƠN GIẢN, CHẮC CHẮN (KHÔNG code mock/TODO):
1. **Chia mảnh & kiểm tra toàn vẹn:** Máy gửi chia file thành các mảnh cố định (mặc định 256 KiB) và tạo manifest chứa: tên file, kích thước, kích thước mảnh, và danh sách hash SHA-256 của từng mảnh (`[]string` hoặc `[][32]byte`). Không cần Merkle tree.
2. **Xác thực & mã hóa:** Máy nhận kết nối máy gửi, xác thực bằng PAKE (`src/pakekey`) để nhận khóa AES-GCM dùng chung của phiên và manifest. Mọi gói dữ liệu truyền qua lại giữa các máy đều mã hóa AES-GCM (`src/crypt`).
3. **Chia sẻ chéo giữa các máy nhận (P2P):**
   - Máy gửi giữ danh sách các máy nhận đang online (địa chỉ + danh sách mảnh máy đó đã tải xong).
   - Mỗi máy nhận vừa tải mảnh từ máy gửi/máy nhận khác, vừa mở port cho các máy nhận khác tải lại những mảnh mình đã có.
   - Ưu tiên tải mảnh còn ít người có trước; nếu 1 máy bị ngắt kết nối thì tự động tải mảnh đó từ máy khác.
   - Mỗi mảnh tải về bắt buộc kiểm tra khớp SHA-256 trước khi ghi vào file và chia sẻ lại.
4. **Hiển thị tiến độ:** In rõ số máy đang tham gia, bao nhiêu % tải từ máy gửi vs tải từ các máy nhận khác, và tổng thời gian hoàn thành.

LÀM THEO 3 GIAI ĐOẠN (mỗi giai đoạn chạy test pass rồi dừng chờ tôi xác nhận):
- Giai đoạn 1: Tạo phần chia mảnh, danh sách hash SHA-256, quản lý mảnh đã có/chưa có, và bộ chọn mảnh cần tải + unit test (`go test -race ./src/swarm/...`).
- Giai đoạn 2: Cài đặt kết nối mã hóa PAKE + AES-GCM, seeder, peer tải/chia sẻ song song, ghép file ra đĩa. Viết test chạy thật 1 máy gửi + 5 máy nhận trên localhost (gồm cả test ngắt 1 máy giữa chừng và test gửi mảnh sai hash bị từ chối). Chạy `go test -race ./src/swarm/...`.
- Giai đoạn 3: Gắn lệnh `croc swarm seed` và `croc swarm join` vào `src/cli/swarm.go` + 1 dòng trong `src/cli/cli.go`, thêm 1 test so sánh thời gian gửi 1-tới-5 (có giới hạn tốc độ máy gửi) giữa swarm và gửi tuần tự, và viết `src/swarm/README.md` hướng dẫn demo.

Bắt đầu Giai đoạn 1 ngay bây giờ.
```

---

## Gợi ý trả lời khi vấn đáp
> "`croc` gốc chỉ gửi 1-1. Phần em thêm cho phép 1 máy phát cho N máy cùng lúc giống cơ chế BitTorrent nhưng được mã hóa đầu cuối bằng mã PAKE của `croc`; các máy nhận chia sẻ chéo mảnh cho nhau và kiểm tra SHA-256 từng mảnh nên máy gửi không bị nghẽn băng thông."

## Lệnh kiểm tra & đẩy code nhanh
```bash
git checkout feat/swarm
go test -race ./src/swarm/...
go build .
git diff --name-only origin/main
git add src/swarm/ src/cli/swarm.go src/cli/cli.go
git commit -m "feat(swarm): add P2P 1-to-N encrypted swarm transfer"
git push origin feat/swarm
```
