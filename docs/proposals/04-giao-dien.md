# Giao diện và trải nghiệm - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. Luồng dữ liệu](#4-luồng-dữ-liệu) | [5. Bảo mật](#5-bảo-mật) | [6. Cấu hình](#6-cấu-hình) | [7. Triển khai](#7-triển-khai) | [8. Chất lượng](#8-chất-lượng-mã) | [9. Rủi ro](#9-rủi-ro-và-giảm-thiểu) | [10. Tham khảo](#10-tham-khảo)

Bỏ mục API và Giám sát của template vì giao diện không có API hay log riêng.

## Tóm tắt

Tài liệu đề xuất giao diện một cửa sổ xoay quanh **thanh ổ đĩa có kính lúp**: dải trên đúng tỉ lệ ổ hệ thống, dải dưới phóng to phần dọn được thành ba đoạn theo nhịp ngày, tuần, tháng. Phần tô đậm trong mỗi đoạn là dung lượng đang chọn.

**Độ ưu tiên**: Cao (người dùng yêu cầu tập trung Layout, UX/UI)

**Tác động dự kiến**: mở ứng dụng là biết dọn được bao nhiêu, bấm một nút là xong.

## 1. Vấn đề

### Hiện trạng

- **BleachBit**: hàng chục ô tick, tên kỹ thuật, không gợi ý nhịp dọn.
- **Storage Sense**: ẩn trong Settings, không cho biết sẽ xoá file nào.

### Ảnh hưởng

- ⏱️ **Khó quyết định**: không biết mục nào quan trọng.
- 🔒 **Xoá mà không hiểu**: thiếu giải thích hậu quả.

### Yêu cầu

1. Người dùng phải thấy tổng dọn được mà không cần bấm gì.
2. Mỗi mục phải xem được là gì, xoá thì sao và gồm những đường dẫn nào.
3. Mọi thao tác phải làm được bằng bàn phím, tương phản đạt WCAG AA.
4. Giao diện phải dùng được ở cửa sổ 860×600 và ở cả nền sáng lẫn tối.

## 2. Tổng quan giải pháp

### Bố cục

```text
+-----------+--------------------------------------+--------------------+
| CleanAll  | Ổ C  còn trống 31 GB / 187,8 GB       | File tạm cũ        |
|           | [######## đang dùng #######|=|trống ] |                    |
| Dọn dẹp   |  \_________ phóng to _______/         | Là gì              |
|           | [##ngày##] [##tuần ] [###tháng   ]   |                    |
| Lịch      | Hàng ngày                    1,6 GB  | Xoá thì sao        |
| Lịch sử   |  [x] File tạm cũ             1,5 GB  | Sẽ xoá 3.292 mục   |
| Cài đặt   |  [x] Báo cáo lỗi              90 MB  |   hub.tar.gz 83 MB |
|           | Hàng tuần                    1,2 GB  |                    |
|           |  [ ] Cache Chrome  đang mở           | [Loại trừ...]      |
|           +--------------------------------------+                    |
|           | Đã chọn 4,2 GB            [Dọn 4,2 GB]                    |
+-----------+-----------------------------------------------------------+
```

- **Căn lề**: chữ căn trái, dung lượng căn phải thành một cột để so nhanh.
- **Chú giải chính là danh sách**: màu của từng nhịp trên thanh trùng màu ở đầu nhóm.

### Màu

| Tên | Sáng | Tối | Dùng cho |
|---|---|---|---|
| Nền | `#E8ECF2` | `#182034` | Khung ngoài |
| Mặt | `#FBFCFE` | `#202A42` | Danh sách, bảng chi tiết |
| Mực | `#1B2340` | `#E6EBF5` | Chữ |
| Xanh chai | `#1C6B57` | `#4FB596` | Hàng ngày, hành động chính |
| Xanh dương | `#3E73B8` | `#7FA9E6` | Hàng tuần |
| Vàng nghệ | `#B97A0A` | `#E3AE45` | Hàng tháng |

### Chữ

**Be Vietnam Pro**, thiết kế riêng cho dấu tiếng Việt, đóng gói trong exe. Một họ chữ, phân cấp bằng cỡ và độ đậm: 26 / 17 / 14 / 12,5.

### Lời văn

- Nút nói đúng việc sẽ làm: "Dọn 4,2 GB", xong thì "Đã dọn 4,2 GB".
- Không doạ, không chấm điểm máy, không dấu chấm than.

### Lợi ích chính

- ✅ **Một điểm nhấn**: chỉ thanh ổ đĩa có chuyển động lớn.
- ✅ **Hiểu trước khi xoá**: bảng chi tiết luôn ở cạnh danh sách.

## 3. Triển khai kỹ thuật

### Kiến trúc

```mermaid
flowchart TD
    subgraph View[Svelte 5]
        A[App.svelte]
        B[DiskLens]
        C[RuleList]
        D[Detail]
        E[Schedule / History / Settings]
    end
    subgraph State[store.svelte.ts]
        S[Trạng thái chung]
    end
    subgraph Bridge[bridge.ts]
        W[Wails runtime]
        M[Dữ liệu giả khi chạy trong trình duyệt]
    end
    A --> B & C & D & E
    B & C & D & E --> S --> W
    S -.->|chế độ dev| M
```

### Trạng thái phải thiết kế

| Trạng thái | Hiển thị |
|---|---|
| Đang quét | Mục hiện dần, nút dọn khoá |
| Không có gì để dọn | Nói rõ máy đã sạch, gợi ý đặt lịch |
| Ứng dụng đang mở | Mục mờ, "Đóng Chrome để dọn mục này" |
| Cần quyền quản trị | Nút mở lại bằng quyền quản trị |
| Đang dọn | Tiến độ theo dung lượng, tên mục, nút Dừng đặt khác chỗ nút Dọn và khoá 0,7 giây đầu để bấm đúp không tự dừng. Sang trang khác vẫn thấy phần trăm ở thanh bên |
| Đã dừng quét | Nói mới xem bao nhiêu nhóm, chỉ còn nút Quét lại |
| Vừa chọn giữ lại | Thông báo nổi ở dưới, không đẩy trang, con trỏ bàn phím nhảy tới nút Hoàn tác; danh sách những gì đang giữ nằm cuối trang |
| Dọn xong | Dung lượng thực, số bỏ qua kèm lý do |
| Lịch hoặc cửa sổ khác vừa dọn | Tự đo lại trong vài giây và nói vừa dọn bao nhiêu |
| File cài đặt hỏng | Nói trước việc đặt lại sẽ làm gì; trang Lịch và Cài đặt khoá, ghi rõ các lần chạy đang tạm ngưng |
| Lỗi | Chuyện gì xảy ra và cách xử lý |

Trước khi dọn luôn có hộp xác nhận. Hộp nêu riêng mục mức `review` và phần an toàn đi kèm, có nút chỉ dọn phần an toàn. Khi chỉ có mục an toàn, người dùng tắt được câu hỏi này (`askSafe`).

### Bàn phím

- **Tab**: cả danh sách là một điểm dừng.
- **Mũi tên, Home, End**: di chuyển giữa các hàng. **Space**: chọn hoặc bỏ. **Enter**: xem chi tiết.
- **Ctrl+Enter**: dọn. **F5**: quét lại. **Esc**: đóng chi tiết. **Ctrl+Z**: hoàn tác lần giữ lại hoặc thôi giữ lại vừa rồi. **Ctrl+1 đến 4**: đổi trang.

## 4. Luồng dữ liệu

```mermaid
sequenceDiagram
    autonumber
    actor N as Người dùng
    participant U as Giao diện
    participant S as Backend
    N->>U: Mở ứng dụng
    U->>S: GetState, StartScan
    S-->>U: Từng mục
    N->>U: Bấm "Dọn 4,2 GB"
    alt Có mục cần cân nhắc hoặc đang bật hỏi lại
        U->>N: Hộp xác nhận, liệt kê những gì sẽ xoá
    end
    U->>S: StartClean
    S-->>U: Tiến độ
    U->>N: "Đã dọn 4,2 GB", thanh ổ đĩa cập nhật
```

## 5. Bảo mật

- **Tên file là dữ liệu lạ**: luôn hiển thị dạng văn bản, không dùng `{@html}`.
- **Không tải tài nguyên ngoài**: phông chữ và mã đóng gói sẵn, có CSP.

## 6. Cấu hình

`theme`: `system` (mặc định), `light`, `dark`.

## 7. Triển khai

1. **Xem** trong trình duyệt với dữ liệu giả để kiểm mọi trạng thái.
2. **Chụp** exe thật ở 860×600 và 1180×760, sáng và tối.

**Rollback**: dùng lại exe bản trước, dữ liệu người dùng không đổi.

## 8. Chất lượng mã

- ✅ **Testing**: test hàm định dạng dung lượng, chọn mục, tính thanh ổ đĩa; kiểm thử thao tác trên giao diện thật.
- ✅ **Tiếp cận**: focus rõ, `prefers-reduced-motion`, vùng `aria-live` cho tiến độ, không chỉ dựa vào màu.

## 9. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Phần dọn được quá nhỏ để thấy trên thanh: 4 GB chỉ là 2% của ổ 188 GB | Trung bình | Cao | Dải phóng to riêng phần này; đoạn trên thanh thật tối thiểu 4 px |
| Bảng chi tiết chật ở cửa sổ nhỏ | Trung bình | Trung bình | Dưới 1040 px chuyển thành lớp trượt, chừa lại thanh nút dưới cùng, bấm ra ngoài là đóng |
| Thiếu WebView2 trên máy khác | Cao | Thấp | Báo lỗi kèm hướng dẫn cài |

## 10. Tham khảo

- [Wails releases](https://github.com/wailsapp/wails/releases)
- [Example cleaner - BleachBit](https://raw.githubusercontent.com/bleachbit/bleachbit/master/doc/example_cleaner.xml)
