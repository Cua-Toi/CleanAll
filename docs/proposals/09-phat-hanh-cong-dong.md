# Phát hành cho cộng đồng - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. Luồng dữ liệu](#4-luồng-dữ-liệu) | [5. Bảo mật](#5-bảo-mật) | [6. Cấu hình](#6-cấu-hình) | [7. Triển khai](#7-triển-khai) | [8. Chất lượng](#8-chất-lượng-mã) | [9. Rủi ro](#9-rủi-ro-và-giảm-thiểu) | [10. Tham khảo](#10-tham-khảo)

Bỏ mục API của template vì tính năng này không thêm endpoint.

## Tóm tắt

Tài liệu đề xuất những gì cần có để người lạ tải, tin và dùng được CleanAll: hai ngôn ngữ, giấy phép, chính sách riêng tư, bản phát hành dựng tự động có mã băm, và kênh báo lỗi an toàn.

**Độ ưu tiên**: Cao

**Tác động dự kiến**: ai cũng tự kiểm chứng được file tải về dựng từ mã nguồn nào.

## 1. Vấn đề

### Hiện trạng

- **Chỉ có tiếng Việt**, dựng tay trên một máy, không giấy phép.
- **Ứng dụng xoá file mà không rõ nguồn gốc** thì không ai nên chạy.

### Yêu cầu

1. Giao diện phải có tiếng Việt và tiếng Anh, tự chọn theo hệ điều hành và đổi được.
2. Bản phát hành phải dựng từ thẻ phiên bản trên CI, kèm SHA-256 và chứng thực nguồn gốc.
3. Ứng dụng không được tự gửi dữ liệu nào ra khỏi máy.
4. Tài liệu phải nói rõ cái gì bị xoá, giới hạn đã biết và cách báo lỗi bảo mật.
5. Không công khai kho mã hay bản phát hành khi chủ dự án chưa đồng ý.

## 2. Tổng quan giải pháp

1. **Dịch** bằng bảng tra theo câu gốc tiếng Việt, dùng chung cho Go và giao diện; test báo hỏng khi thiếu câu.
2. **Thêm** `LICENSE` (MIT), `README` hai ngôn ngữ, `PRIVACY`, `SECURITY`, `CONTRIBUTING`, `CHANGELOG`, mẫu báo lỗi.
3. **Dựng** Windows và macOS bằng GitHub Actions khi đẩy thẻ `v*`, tạo bản nháp phát hành.
4. **Chuẩn bị** manifest cho winget; Homebrew chờ tới khi ứng dụng được công chứng.

### Lợi ích chính

- ✅ **Kiểm chứng được**: mã băm và chứng thực gắn với đúng commit.
- ✅ **Dễ góp luật dọn**: có hướng dẫn và test bắt buộc.

## 3. Triển khai kỹ thuật

```mermaid
flowchart TD
    T[Thẻ v1.1.0] --> CI[GitHub Actions]
    CI --> W[Windows: test, dựng zip]
    CI --> M[macOS: test, dựng app]
    W --> R[Bản nháp phát hành]
    M --> R
    R --> H[SHA256SUMS và chứng thực]
    H --> P{Chủ dự án duyệt}
    P -->|đồng ý| Pub[Công khai]
```

## 4. Luồng dữ liệu

```mermaid
sequenceDiagram
    autonumber
    participant D as Chủ dự án
    participant G as GitHub Actions
    participant U as Người dùng
    D->>G: Đẩy thẻ phiên bản
    G->>G: Test, dựng, tính mã băm
    G-->>D: Bản nháp
    D->>G: Bấm phát hành
    U->>G: Tải về và đối chiếu mã băm
```

## 5. Bảo mật

- **Quyền CI**: chỉ đọc theo mặc định; chỉ bước phát hành được ghi. Action được ghim theo mã commit.
- **Chữ ký**: chưa có. Windows SmartScreen và macOS Gatekeeper sẽ cảnh báo. Có thể xin SignPath Foundation (miễn phí cho mã nguồn mở) và tài khoản Apple Developer.
- **Không có tự cập nhật**: Cài đặt chỉ có liên kết mở trang phát hành bằng trình duyệt.

## 6. Cấu hình

`language`: `system`, `vi` hoặc `en`. Địa chỉ kho mã được đưa vào lúc dựng; bản dựng tay không có thì ẩn liên kết.

## 7. Triển khai

1. **Duyệt** tên kho, giấy phép và người giữ bản quyền.
2. **Đẩy** mã, chờ CI xanh.
3. **Gắn** thẻ, thử bản nháp trên máy sạch.
4. **Công khai**, rồi gửi manifest winget.

**Rollback**: thu hồi bản phát hành và ra bản vá. Bản người dùng đã tải về thì không thu hồi được.

## 8. Chất lượng mã

- ✅ **Testing**: mọi câu có bản dịch, tham số `%s` khớp nhau giữa hai ngôn ngữ, bộ test chạy trên cả hai hệ điều hành.

## 9. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Xoá nhầm trên máy cấu hình lạ | Cao | Thấp | Danh mục cố định, `guard`, nhật ký từng file, mặc định không tự chạy |
| Cảnh báo chưa ký làm người dùng bỏ đi | Trung bình | Cao | Giải thích trong README, mã băm, xin chữ ký |
| Diệt virus nhận nhầm | Trung bình | Trung bình | Không nén exe, gửi mẫu cho hãng khi bị báo |

## 10. Tham khảo

- [SignPath Foundation - điều kiện](https://signpath.org/terms)
- [Giá runner GitHub Actions](https://docs.github.com/en/billing/reference/actions-runner-pricing)
