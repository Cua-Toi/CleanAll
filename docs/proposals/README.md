# CleanAll - Danh mục đề xuất

CleanAll là ứng dụng Windows và macOS quét những thứ dọn được mà không ảnh hưởng dữ liệu, chia theo nhịp hàng ngày / hàng tuần / hàng tháng, dọn thủ công hoặc theo lịch.

| # | Tính năng | Tài liệu | Phụ thuộc |
|---|---|---|---|
| 1 | Quét và phân loại | [01-quet-va-phan-loai.md](01-quet-va-phan-loai.md) | - |
| 2 | Dọn an toàn | [02-don-an-toan.md](02-don-an-toan.md) | 1 |
| 3 | Lịch tự động | [03-lich-tu-dong.md](03-lich-tu-dong.md) | 1, 2 |
| 4 | Giao diện và trải nghiệm | [04-giao-dien.md](04-giao-dien.md) | 1, 2, 3, 5 |
| 5 | Lịch sử, loại trừ và cài đặt | [05-lich-su-va-cai-dat.md](05-lich-su-va-cai-dat.md) | 2 |
| 6 | Bản build dự án và phiên bản cũ | [06-build-va-phien-ban-cu.md](06-build-va-phien-ban-cu.md) | 1, 2 |
| 7 | Quét mọi ổ đĩa và xem thứ gì chiếm chỗ | [07-quet-moi-o-dia.md](07-quet-moi-o-dia.md) | 1, 2, 4, 6 |
| 8 | Bản macOS | [08-ban-macos.md](08-ban-macos.md) | 1 đến 7 |
| 9 | Phát hành cho cộng đồng | [09-phat-hanh-cong-dong.md](09-phat-hanh-cong-dong.md) | 1 đến 8 |
| 10 | Quét sâu toàn bộ ổ cứng | [10-quet-sau.md](10-quet-sau.md) | 1, 2, 5, 7 |
| 11 | Docker và máy ảo điện thoại | [11-docker-va-may-ao.md](11-docker-va-may-ao.md) | 2, 10 |
| 12 | Bản sao lưu | [12-ban-sao-luu.md](12-ban-sao-luu.md) | 2, 10 |

## Quyết định chung

- **Nền tảng**: Go 1.26, Wails v3.2.0, Svelte 5, một file `CleanAll.exe` trên Windows và `CleanAll.app` trên macOS. Dùng WebView có sẵn của hệ điều hành.
- **Không có tiến trình nền**: lịch chạy bằng Task Scheduler hoặc launchd. Ứng dụng không nằm ở khay hệ thống.
- **Nguyên tắc**: không chứng minh được là an toàn thì không xoá. Học từ Mole ("When Mole cannot prove an item is safe to change, it skips or refuses it").
- **Không làm**: dọn registry, xoá `WinSxS`, xoá Prefetch, dọn Downloads, xoá cookie/mật khẩu/lịch sử duyệt web, doạ người dùng bằng "điểm sức khoẻ máy".

## Tham khảo đã dùng

| Nguồn | Điều lấy về | Điều không lấy |
|---|---|---|
| BleachBit | Quy tắc khai báo; chặn khi ứng dụng đang chạy; mỗi mục có mô tả và cảnh báo | Xoá mọi thứ trong Temp; danh sách hàng trăm ô tick |
| Mole | Đường dẫn cấm, danh sách loại trừ, ngưỡng 7 ngày cho bản build, dừng khi không đọc được danh sách loại trừ | Giao diện dòng lệnh |
| Storage Sense | Nhịp ngày/tuần/tháng; ngưỡng ngày cho Thùng rác | Không cho biết đã xoá gì, chỉ dọn ổ hệ thống |

Bản Mole cho Windows và trang chính sách registry của Microsoft không đọc được nội dung khi nghiên cứu, nên không trích dẫn.
