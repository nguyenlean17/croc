# Hướng dẫn làm việc nhóm — Fork `nguyenlean17/croc`

Chào mừng cả nhóm đến với bản fork phát triển 4 tính năng mới cho `croc` tại:
**https://github.com/nguyenlean17/croc**

Mỗi thành viên phụ trách **1 nhánh riêng** và **1 thư mục riêng** để cả 4 người có thể nhờ AI viết code song song mà không bị xung đột (merge conflict).

---

## 1. Chuẩn bị môi trường trên máy

1. **Cài Git:** [https://git-scm.com/downloads](https://git-scm.com/downloads)
2. **Cài Go (bản 1.24 trở lên):** [https://go.dev/dl/](https://go.dev/dl/)
   > Go 1.24+ sẽ tự động tải đúng phiên bản toolchain khai báo trong `go.mod`.
3. **Clone repo và chuyển sang nhánh của bạn:**

```bash
git clone https://github.com/nguyenlean17/croc.git
cd croc
git checkout <nhanh-cua-ban>
```

---

## 2. Phân công 4 thành viên & Phạm vi file

| Thành viên | Tính năng | Nhánh Git | File Prompt | Thư mục được phép sửa / tạo mới |
| :--- | :--- | :--- | :--- | :--- |
| **Thành viên 1** | Gửi file 1-tới-N P2P (`croc swarm`) | `feat/swarm` | [`team/prompts/01-swarm.md`](prompts/01-swarm.md) | `src/swarm/`, `src/cli/swarm.go`, + 1 dòng trong `src/cli/cli.go` |
| **Thành viên 2** | Đồng bộ thư mục & Delta Sync (`croc sync`) | `feat/sync` | [`team/prompts/02-sync.md`](prompts/02-sync.md) | `src/syncengine/`, `src/cli/sync.go`, + 1 dòng trong `src/cli/cli.go` |
| **Thành viên 3** | Duyệt & gắn ổ đĩa từ xa (`croc remote`) | `feat/remotefs` | [`team/prompts/03-remotefs.md`](prompts/03-remotefs.md) | `src/remotefs/`, `src/cli/remotefs.go`, + 1 dòng trong `src/cli/cli.go` |
| **Thành viên 4** | Daemon chạy nền & TUI (`croc daemon`) | `feat/daemon` | [`team/prompts/04-daemon.md`](prompts/04-daemon.md) | `src/daemon/`, `cmd/crocd/`, `src/cli/daemon.go`, + 1 dòng trong `src/cli/cli.go` |

### Luật sống còn (bắt buộc tuân thủ)
- **KHÔNG BAO GIỜ** sửa `src/croc/croc.go`, `src/tcp/tcp.go`, hoặc thư mục của thành viên khác.
- Trong `src/cli/cli.go`, **chỉ thêm đúng 1 dòng** đăng ký lệnh của mình.

---

## 3. Hướng dẫn Vibe-Code mượt nhất (GPT Pro / Codex & Antigravity)

### Dành cho các bạn dùng GPT Pro / Codex
- **Khuyên dùng Codex kết nối trực tiếp vào repo `nguyenlean17/croc`** (hoặc dùng Codex CLI ngay trong thư mục `croc` trên máy) — **hạn chế copy-paste từng đoạn code từ khung chat**, rất dễ lệch dòng và lỗi biên dịch.
- Quy trình từng bước:
  1. Chuyển đúng sang nhánh của bạn (`git checkout feat/...`).
  2. Mở file prompt tương ứng trong `team/prompts/`, copy toàn bộ khối prompt trong khung code và dán cho AI.
  3. Prompt được chia làm **3 Giai đoạn**. Sau mỗi giai đoạn, kiểm tra AI đã chạy lệnh `go test -race ...` báo **`PASS`** chưa.
  4. Khi đã `PASS`, nhắn tiếp: **"Tốt rồi, làm tiếp Giai đoạn 2"** (rồi **"Giai đoạn 3"**). Nếu gặp lỗi, copy nguyên thông báo lỗi dán ngược lại cho AI sửa.

### Dành cho bạn dùng Antigravity
- Mở thư mục `croc` đã clone làm workspace, chuyển sang nhánh của bạn và dán prompt tương ứng trong `team/prompts/`.

---

## 4. Đẩy code & Tạo Pull Request (PR)

Sau khi xong cả 3 giai đoạn và kiểm tra theo [`team/CHECKLIST_PR.md`](CHECKLIST_PR.md):

```bash
git status
git add .
git commit -m "feat(<ten-tinh-nang>): hoan thanh tinh nang"
git push origin <nhanh-cua-ban>
```

> [!CAUTION]
> **CẢNH BÁO QUAN TRỌNG KHI TẠO PULL REQUEST TRÊN GITHUB:**
> Khi bấm **New Pull Request**, hãy kiểm tra kỹ mục **Base repository** ở góc trên bên trái:
> - **Base repository PHẢI LÀ `nguyenlean17/croc`** (branch `main`).
> - **TUYỆT ĐỐI KHÔNG** chọn `schollz/croc` (repo gốc của tác giả).
