# Quét mọi ổ đĩa và xem thứ gì chiếm chỗ - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. Luồng dữ liệu](#4-luồng-dữ-liệu) | [5. Bảo mật](#5-bảo-mật) | [6. Cấu hình](#6-cấu-hình) | [7. Triển khai](#7-triển-khai) | [8. Chất lượng](#8-chất-lượng-mã) | [9. Rủi ro](#9-rủi-ro-và-giảm-thiểu) | [10. Tham khảo](#10-tham-khảo)

Bỏ mục Giám sát của template vì dùng chung nhật ký với đề xuất 5.

## Tóm tắt

Tài liệu đề xuất mở rộng CleanAll từ ổ hệ thống sang mọi ổ trong máy, gồm hai phần: bộ quét rác nhìn cả các ổ khác, và trang "Xem ổ đĩa" cho biết từng thư mục, từng file lớn đang chiếm bao nhiêu.

**Độ ưu tiên**: Cao

**Tác động dự kiến**: trên máy khảo sát, ổ D và E có 527 GB mà bản 1.0 không nhìn tới.

## 1. Vấn đề

### Hiện trạng

- **Chỉ nhìn ổ C**: Thùng rác, cache và thanh dung lượng đều gắn với ổ hệ thống.
- **Bản build chỉ được tìm ở Desktop và Documents**, trong khi dự án thường nằm ở ổ khác.
- **Ổ đầy vì thứ không phải rác**: người dùng không biết thư mục nào to để tự quyết.

### Ảnh hưởng

- 📉 **Bỏ sót chỗ trống** ở mọi ổ trừ C.

### Yêu cầu

1. Phải quét mọi ổ cứng gắn trong và ngoài; người dùng tắt được từng ổ.
2. Không bao giờ đụng ổ mạng và ổ đám mây.
3. Ngoài các vị trí cache đã biết, chỉ được đề nghị xoá thứ có dấu hiệu nhận dạng chắc chắn.
4. Kết quả phải cho biết từng mục nằm ở ổ nào.
5. Trang "Xem ổ đĩa" chỉ đọc, không có nút xoá, và phải huỷ được.

## 2. Tổng quan giải pháp

### Quét rác trên mọi ổ

1. **Liệt kê** ổ cố định bằng `GetLogicalDrives` và `GetDriveType`; trên macOS là `/` và các ổ cục bộ trong `/Volumes`.
2. **Mở rộng** quy tắc bằng biến `{drives}`: Thùng rác của từng ổ, cache dựng hình của Steam ở `SteamLibrary`.
3. **Theo** biến môi trường khi người dùng đã chuyển cache sang ổ khác: `TEMP`, `GOCACHE`, `npm_config_cache`, `PIP_CACHE_DIR`, `CARGO_HOME`, `GRADLE_USER_HOME`.
4. **Đi một lượt** qua các thư mục dự án để tìm `target` của Cargo và `node_modules` không ai đụng tới, trên mọi ổ được bật.

Quy tắc mới, đều ở mức `review` nên không bao giờ tự chạy:

| Quy tắc | Dấu hiệu bắt buộc | Tuổi |
|---|---|---|
| `node-modules` | Có `package.json` và một file khoá (`package-lock.json`, `pnpm-lock.yaml`, `yarn.lock`, `bun.lock*`) ở thư mục cha | Dự án không đổi trong 30 ngày |
| `cargo-target` | Như đề xuất 6 | 7 ngày |

### Xem ổ đĩa

1. **Đi** toàn bộ một ổ, cộng dung lượng theo thư mục.
2. **Hiện** thư mục lớn nhất theo từng cấp, bấm để vào sâu, và 100 file lớn nhất.
3. **Mở vị trí** bằng Explorer hoặc Finder. Việc xoá do người dùng tự làm ở đó, nơi có Thùng rác.

### Lợi ích chính

- ✅ **Thấy hết**: không ổ nào bị bỏ sót.
- ✅ **Không đoán**: thứ không nhận ra chắc chắn thì chỉ hiện, không đề nghị xoá.

## 3. Triển khai kỹ thuật

```mermaid
flowchart TD
    D[osfs.Drives] --> R[Quy tắc có biến drives]
    D --> F[Tìm dự án một lượt]
    R --> S[scan.Run]
    F --> S
    D --> T[usage.Walk]
    S --> UI1[Trang Dọn dẹp]
    T --> UI2[Trang Xem ổ đĩa]
    S --> C[clean, qua guard]
```

`usage.Walk` không có đường nào tới `clean`.

### API nội bộ

- `GetState().drives`: danh sách ổ, dung lượng, đang bật hay tắt.
- `StartUsage(drive)`: chạy nền, phát `usage:progress` và `usage:done`.
- `GetUsage(path)`: con trực tiếp của một thư mục, lớn trước, tối đa 200.
- `GetBigFiles()`: 100 file lớn nhất.
- `SetDrive(drive, on)`: bật tắt một ổ.

## 4. Luồng dữ liệu

```mermaid
sequenceDiagram
    autonumber
    participant U as Người dùng
    participant A as service.App
    participant W as usage.Walk
    U->>A: Chọn ổ D, bấm Xem
    A->>W: Đi song song
    W-->>U: Số file, dung lượng đã xem
    W-->>A: Cây dung lượng
    U->>A: Vào một thư mục
    A-->>U: Con trực tiếp, lớn trước
```

## 5. Bảo mật

- **Ổ lạ**: Thùng rác chỉ đọc phần của tài khoản đang dùng.
- **`TEMP` trỏ sai chỗ**: chỉ nhận khi tên thư mục là `temp` hoặc `tmp`, để `TEMP=D:\` không biến cả ổ thành file tạm.
- **Dữ liệu cá nhân**: Tài liệu, Ảnh, Tải xuống vẫn bị cấm; chỉ hai quy tắc dự án được miễn, và phải đúng tên thư mục cùng dấu hiệu ở trên.
- **Dự án đang dùng**: đọc thư mục làm việc của mọi tiến trình `node`, `bun`, `deno`, và hỏi lại ngay trước khi xoá. Có tiến trình mà không đọc được thì giữ hết `node_modules`.
- **Không tìm dự án trong**: thư mục đồng bộ đám mây, `inetpub`, phần ruột ứng dụng đã cài (`resources\app`) và hồ sơ của tài khoản khác.
- **`TEMP` đã dời ra ngoài hồ sơ**: thành mục cần cân nhắc `moved-temp`, không tự dọn.
- **Liên kết**: không đi theo junction, symlink hay ổ gắn vào thư mục.

## 6. Cấu hình

`drivesOff`: danh sách ổ đã tắt, mặc định rỗng. Trên Windows lưu mã định danh của ổ, vì chữ cái của ổ rời đổi được. `projectRoots` của bản 1.0 được bỏ.

## 7. Triển khai

Phát hành ở bản 1.1.

**Rollback**: tắt ổ trong Cài đặt. `node_modules` đã xoá thì cài lại bằng file khoá; bản sửa tay bên trong `node_modules` không khôi phục được.

## 8. Chất lượng mã

- ✅ **Testing**: hai ổ giả, `TEMP` trỏ vào gốc ổ, dự án thiếu file khoá, `node_modules` lồng nhau, liên kết vòng, huỷ giữa chừng.

## 9. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Ổ cơ hoặc ổ lớn làm lần quét đầu lâu | Trung bình | Cao | Chạy song song, hiện dần kết quả, tắt được từng ổ |
| Dự án cũ mất gói không còn trên mạng | Trung bình | Thấp | Mức `review`, nói rõ hậu quả |
| Ổ exFAT không hỗ trợ kiểm tra trước khi xoá | Thấp | Trung bình | Giữ nguyên và nêu lý do |

## 10. Tham khảo

- [GetDriveType](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-getdrivetypew)
- [Mole README - purge, analyze](https://raw.githubusercontent.com/tw93/Mole/main/README.md)
