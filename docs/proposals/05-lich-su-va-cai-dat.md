# Lịch sử, loại trừ và cài đặt - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. API](#4-api-nội-bộ) | [5. Luồng dữ liệu](#5-luồng-dữ-liệu) | [6. Bảo mật](#6-bảo-mật) | [7. Cấu hình](#7-cấu-hình) | [8. Triển khai](#8-triển-khai) | [9. Log](#9-giám-sát-và-log) | [10. Chất lượng](#10-chất-lượng-mã) | [11. Rủi ro](#11-rủi-ro-và-giảm-thiểu) | [12. Tham khảo](#12-tham-khảo)

## Tóm tắt

Tài liệu đề xuất nơi lưu cấu hình, danh sách đường dẫn không được đụng tới và nhật ký từng lượt dọn. Khi có nghi ngờ, người dùng tra được chính xác file nào đã bị xoá, lúc nào, bởi lượt nào.

**Độ ưu tiên**: Cao cho loại trừ, Trung bình cho lịch sử

**Tác động dự kiến**: tự động dọn mà vẫn kiểm chứng được.

## 1. Vấn đề

### Hiện trạng

- **Không dấu vết**: Storage Sense xoá xong không liệt kê đã xoá gì.
- **Ngoại lệ riêng**: người dùng có thư mục trong Temp cần giữ.

### Ảnh hưởng

- 🔒 **Mất niềm tin**: không kiểm chứng được thì không ai dám bật tự động.

### Yêu cầu

1. Mỗi lượt dọn phải có bản ghi gồm thời điểm, nguồn, dung lượng và lý do bỏ qua.
2. Người dùng phải mở được danh sách file đã xoá của từng lượt.
3. Đường dẫn loại trừ phải có hiệu lực với cả dọn tay lẫn tự động.
4. File cài đặt hỏng thì phải từ chối dọn, không âm thầm dùng mặc định.
5. Hai cửa sổ cùng mở (thường và quản trị) không được ghi đè thay đổi của nhau.

## 2. Tổng quan giải pháp

1. **Lưu** từng thay đổi vào `settings.json`: đọc bản mới nhất, sửa rồi ghi trong một mutex liên tiến trình, qua file tạm rồi đổi tên.
2. **Ghi** mỗi lượt thành một dòng trong `history.jsonl`.
3. **Ghi** từng đường dẫn vào `logs\<runId>.log`.
4. **Giữ** 200 lượt gần nhất, xoá log kèm theo lượt cũ.

### Lợi ích chính

- ✅ **Kiểm chứng được**: có danh sách đầy đủ, không chỉ con số.
- ✅ **Bền**: một dòng lịch sử hỏng không làm mất các dòng khác.

## 3. Triển khai kỹ thuật

```mermaid
flowchart TD
    UI[Trang Cài đặt và Lịch sử] --> S[service.App]
    S --> ST[store.Settings]
    S --> H[store.History]
    C[clean.Cleaner] --> H
    C --> ST
    ST --> F1[(settings.json)]
    H --> F2[(history.jsonl)]
    H --> F3[(logs/runId.log)]
```

Tất cả nằm trong `%LOCALAPPDATA%\CleanAll`.

## 4. API nội bộ

#### `SaveSettings(p Patch) (Settings, error)`

**Mục đích**: đổi `tempAgeDays`, `theme` hoặc `askSafe`, hoặc xác nhận đã xem lại danh sách giữ lại (`keepLost`). Trường không gửi thì giữ nguyên.

**Lỗi**: `invalid` khi `tempAgeDays` ngoài 1-30.

#### `EditFolder(field, path string, add bool) (Settings, error)`

**Mục đích**: thêm hoặc bỏ đúng một thư mục trong `exclusions`.

**Lỗi**: `invalid` khi đường dẫn không tuyệt đối; bị từ chối khi đang dọn.

#### `ResetSettings() (Settings, error)`

**Mục đích**: thay file hỏng bằng mặc định và tắt lịch. File cũ được chép thành `settings-hong-<thời điểm>.json`. `exclusions` và `tempAgeDays` được cố đọc lại từ file cũ. File đang tốt thì không đổi gì. Giao diện bỏ chọn mọi mục và nhắc người dùng xem lại danh sách giữ lại.

#### `Stamp() string`

**Mục đích**: cho giao diện biết có lượt dọn nào vừa chạy ngoài cửa sổ này. `StartClean` cũng từ chối kết quả quét có trước lượt đó.

#### `GetHistory() []Run`

```json
{ "id": "20261231-190000", "trigger": "manual", "bytes": 4200000000, "drives": { "C:\\": 4200000000 }, "items": [] }
```

#### `OpenLog(runId string) error`

**Mục đích**: mở log bằng trình soạn thảo mặc định. `runId` phải khớp mẫu `^\d{8}-\d{6}(-\d+)?$`.

## 5. Luồng dữ liệu

```mermaid
sequenceDiagram
    autonumber
    participant U as Giao diện
    participant S as Store
    participant F as Ổ đĩa
    U->>S: SaveSettings (chỉ phần thay đổi)
    S->>F: Lấy mutex, đọc bản mới nhất
    alt Không hợp lệ
        S-->>U: invalid kèm trường sai
    else
        S->>F: Ghi settings.json.tmp, đổi tên
        S-->>U: Cài đặt đã chuẩn hoá
    end
```

## 6. Bảo mật

- **Log có đường dẫn riêng tư**: chỉ lưu trên máy, nằm trong hồ sơ người dùng, không gửi đi đâu.
- **`unpicked`**: mục an toàn mà người dùng đã bỏ chọn, để lần mở sau không chọn sẵn. Lịch cũng bỏ qua các mục này, cộng thêm danh sách riêng `autoOff`. Mục cần cân nhắc không bao giờ được nhớ là đã chọn.
- **`OpenLog`**: chỉ nhận mã lượt, không nhận đường dẫn, để tránh mở file tuỳ ý.

## 7. Cấu hình

```json
{ "version": 1, "tempAgeDays": 3, "theme": "system", "drivesOff": [], "language": "system", "exclusions": [], "autoOff": [], "unpicked": [], "askSafe": true, "keepLost": false, "schedule": {} }
```

## 8. Triển khai

Lần chạy đầu tạo `settings.json` với giá trị mặc định.

**Rollback**: xoá `%LOCALAPPDATA%\CleanAll` để về mặc định; lịch sử mất theo và không khôi phục được.

## 9. Giám sát và log

- **Error**: không ghi được lịch sử thì lượt dọn vẫn xong nhưng giao diện phải báo.

## 10. Chất lượng mã

- ✅ **Testing**: file hỏng, file thiếu, cửa sổ giữ bản cũ, dòng lịch sử hỏng, cắt bớt lượt cũ, chuẩn hoá đường dẫn khác hoa thường.

## 11. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Ổ đầy nên không ghi được cài đặt | Trung bình | Trung bình | Ghi file tạm trước, giữ bản cũ nếu lỗi |
| File hỏng làm mất danh sách giữ lại | Cao | Thấp | Từ chối dọn, đọc lại phần còn cứu được, cất file cũ, bỏ chọn mọi mục |
| Log phình to | Thấp | Thấp | Giới hạn 200 lượt |

## 12. Tham khảo

- [Mole README - whitelist và operations.log](https://raw.githubusercontent.com/tw93/Mole/main/README.md)
