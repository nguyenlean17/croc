<!--
LƯU Ý QUAN TRỌNG:
Hãy kiểm tra mục "Base repository" ở trên là `nguyenlean17/croc` (branch `main`).
KHÔNG tạo Pull Request nhầm sang `schollz/croc`!
-->

## Tính năng & Nhánh
- [ ] Thành viên 1: `feat/swarm` (`croc swarm`)
- [ ] Thành viên 2: `feat/sync` (`croc sync`)
- [ ] Thành viên 3: `feat/remotefs` (`croc remote`)
- [ ] Thành viên 4: `feat/daemon` (`croc daemon`)

## Kiểm tra trước khi merge
- [ ] `git diff --name-only origin/main` chỉ chứa thư mục được phân công, `src/cli/<file>.go` và 1 dòng trong `src/cli/cli.go` (không sửa `src/croc/croc.go` hay `src/tcp/tcp.go`)
- [ ] `go test -race ./src/<pkg>/...` đạt 100% (`PASS`)
- [ ] `go build .` biên dịch thành công
- [ ] Có `src/<pkg>/README.md` hướng dẫn chạy demo

## Tóm tắt thay đổi
- 

## Kết quả chạy test
```text
(dán output của go test -race ... vào đây)
```

## Hướng dẫn chạy demo
1. 
2. 
