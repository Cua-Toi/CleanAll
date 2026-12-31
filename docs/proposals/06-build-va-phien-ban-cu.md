# Bản build dự án và phiên bản cũ - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. Luồng dữ liệu](#4-luồng-dữ-liệu) | [5. Bảo mật](#5-bảo-mật) | [6. Cấu hình](#6-cấu-hình) | [7. Triển khai](#7-triển-khai) | [8. Chất lượng](#8-chất-lượng-mã) | [9. Rủi ro](#9-rủi-ro-và-giảm-thiểu) | [10. Tham khảo](#10-tham-khảo)

Bỏ mục API và Giám sát của template vì dùng chung với đề xuất 1 và 2.

## Tóm tắt

Tài liệu đề xuất hai quy tắc mức `review` cho thứ chiếm chỗ nhiều nhất trên máy lập trình: file trung gian của Cargo và phiên bản cũ mà ứng dụng tự cập nhật để lại.

**Độ ưu tiên**: Trung bình (dung lượng lớn nhưng cần người dùng quyết định)

**Tác động dự kiến**: trên máy khảo sát, một thư mục `target` từng lên 29,7 GB sau hai ngày.

## 1. Vấn đề

### Hiện trạng

- **`target` lẫn thứ cần giữ**: `deskflow\target` có cả `testdata` và `shots`, nên không thể xoá nguyên thư mục.
- **Bản cũ bị bỏ lại**: Zalo giữ 3 phiên bản, Postman và MongoDB Compass mỗi thứ 2.

### Ảnh hưởng

- 📈 **Chiếm chỗ lớn nhất**: bản build là nguyên nhân chính làm đầy ổ C.

### Yêu cầu

1. Chỉ được xoá thư mục trung gian do Cargo tạo, giữ mọi thứ khác trong `target`.
2. Không được đụng bản build hoạt động trong 7 ngày gần đây hoặc khi `cargo` đang chạy.
3. Luôn phải giữ phiên bản mới nhất và phiên bản đang chạy.
4. Hai quy tắc này không bao giờ được chạy tự động.

## 2. Tổng quan giải pháp

### Bản build Cargo

1. **Tìm** `CACHEDIR.TAG` cạnh `.rustc_info.json`, sâu tối đa 9 cấp trên mọi ổ đang bật (xem [đề xuất 07](07-quet-moi-o-dia.md)).
2. **Xác định** thư mục profile là thư mục có con `.fingerprint`, hoặc có file khoá `.cargo-lock`, `.cargo-build-lock`. Từ 1.100, Cargo không còn tạo `.fingerprint`.
3. **Chọn** riêng các con `.fingerprint`, `build`, `deps`, `incremental`.
4. **Bỏ qua** cả profile nếu có thay đổi trong 7 ngày.

### Phiên bản cũ

1. **Khớp** thư mục dạng `app-1.2.3` hoặc `Zalo-26.12.20` tại vị trí đã biết.
2. **So** theo số phiên bản, giữ bản lớn nhất.
3. **Giữ** thêm mọi phiên bản có tiến trình đang chạy từ đó.

### Lợi ích chính

- ✅ **Giữ file exe**: kết quả build cuối nằm ngoài các thư mục bị xoá.
- ✅ **Đúng dung lượng**: file hardlink dùng chung chỉ tính khi mọi liên kết đều bị xoá.

## 3. Triển khai kỹ thuật

```mermaid
flowchart TD
    P[Các ổ đang bật] --> F[Tìm target thật]
    F --> K{Có .fingerprint hoặc file khoá?}
    K -->|không| X[Bỏ qua]
    K -->|có| T{Nguội hơn 7 ngày?}
    T -->|không| X
    T -->|có| U[4 thư mục trung gian]
    V[Thư mục phiên bản] --> S[So phiên bản]
    S --> N[Giữ bản mới nhất và bản đang chạy]
    N --> U2[Bản cũ còn lại]
```

## 4. Luồng dữ liệu

```mermaid
sequenceDiagram
    autonumber
    participant C as Scanner
    participant D as Ổ đĩa
    participant U as Giao diện
    C->>D: Tìm CACHEDIR.TAG trên các ổ đang bật
    D-->>C: Danh sách target
    C->>D: Đo từng profile
    C-->>U: Mục mức review, không tick sẵn
    U->>U: Yêu cầu xác nhận khi chọn
```

## 5. Bảo mật

- **Vùng được bảo vệ**: dự án thường nằm trên Desktop, nơi `guard` cấm. Quy tắc `cargo` được miễn đúng lệnh cấm này, nhưng tên đơn vị phải thuộc 4 tên cho phép và cha phải là profile Cargo.
- **Không đọc mã nguồn**: chỉ xem tên file và thời gian.

## 6. Cấu hình

Không cần cấu hình: dự án được tự tìm trên mọi ổ đang bật. Tắt ổ hoặc thêm thư mục vào Luôn giữ lại để bỏ qua.

## 7. Triển khai

Phát hành cùng bản đầu.

**Rollback**: bản build tạo lại bằng `cargo build`. Phiên bản cũ của ứng dụng đã xoá thì không quay lui được nếu không tải lại bộ cài.

## 8. Chất lượng mã

- ✅ **Testing**: `target` giả có `testdata`, profile nóng và nguội, thư mục tên `target` không phải của Cargo, thứ tự `26.9.10 < 26.12.10`.

## 9. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Build lại lần đầu lâu | Trung bình | Cao | Nói rõ trước khi xoá, chỉ chọn profile nguội |
| Ứng dụng đổi cách đặt tên phiên bản | Trung bình | Thấp | Không khớp mẫu thì bỏ qua |

## 10. Tham khảo

- [Mole README - purge](https://raw.githubusercontent.com/tw93/Mole/main/README.md)
