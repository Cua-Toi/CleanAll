# Quét và phân loại - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. API](#4-api-nội-bộ) | [5. Luồng dữ liệu](#5-luồng-dữ-liệu) | [6. Bảo mật](#6-bảo-mật) | [7. Cấu hình](#7-cấu-hình) | [8. Triển khai](#8-triển-khai) | [9. Log](#9-giám-sát-và-log) | [10. Chất lượng](#10-chất-lượng-mã) | [11. Rủi ro](#11-rủi-ro-và-giảm-thiểu) | [12. Tham khảo](#12-tham-khảo)

## Tóm tắt

Tài liệu đề xuất bộ quét chỉ đọc, thay cho việc dò tay từng thư mục. Khi mở ứng dụng, CleanAll chạy song song một bộ quy tắc khai báo sẵn, trả về từng mục kèm dung lượng, nhịp dọn và lý do an toàn.

**Độ ưu tiên**: Cao (mọi tính năng khác dựa vào đây)

**Tác động dự kiến**: biết ngay dọn được gì, không cần mở từng thư mục trong `AppData`.

## 1. Vấn đề

### Hiện trạng

- **Đầy ổ**: ngày 2026-12-31, ổ C (187,8 GB) chỉ còn 0,3 GB trống.
- **Dò thủ công**: cache nằm rải ở hơn 30 vị trí trong `%LOCALAPPDATA%`, `%APPDATA%`, `%USERPROFILE%` và `C:\Windows`.
- **Số liệu dễ sai**: `EdgeCore` hiện 2,85 GB nhưng xoá chỉ được 0,02 GB vì dùng hardlink. `Local\Docker` là junction sang ổ E.

### Ảnh hưởng

- ⏱️ **Tốn thời gian**: mỗi lần đầy ổ phải tìm lại từ đầu.
- 📈 **Lặp lại**: cache của Go, npm và trình duyệt tự phình lại.
- 🔒 **Dễ xoá nhầm**: Temp của máy này có bản sao lưu `deskflow.db` nằm lẫn với rác.

### Yêu cầu

Theo yêu cầu của người dùng ngày 2026-12-31:

1. Ứng dụng phải quét những thứ dọn được mà không gây vấn đề.
2. Mỗi mục phải thuộc nhịp hàng ngày, hàng tuần hoặc hàng tháng.
3. Quét không được sửa hay xoá bất kỳ file nào.
4. Mỗi mục phải nói rõ nó là gì và xoá thì chuyện gì xảy ra.

## 2. Tổng quan giải pháp

### Giải pháp đề xuất

1. **Nạp** danh mục quy tắc biên dịch sẵn trong exe, không tải từ mạng.
2. **Phân giải** biến môi trường và mẫu đường dẫn, bỏ vị trí không tồn tại.
3. **Đo** từng đơn vị xoá (`Unit`: một file hoặc một thư mục), lấy thời điểm mới nhất trong cả cây.
4. **Trả về** từng mục ngay khi đo xong.

### Phân loại

| Nhịp | Tiêu chí | Quy tắc |
|---|---|---|
| Hàng ngày | Sinh liên tục, không ai cần lại | File tạm cũ, nhật ký cũ, INetCache |
| Hàng tuần | Tự tạo lại, xoá thường xuyên quá thì ứng dụng chậm lại | Cache trình duyệt, Cursor/VS Code/Antigravity, Zalo, Postman, Discord, Slack, Remote Desktop, crash dump |
| Hàng tháng | Tải lại hoặc biên dịch lại tốn thời gian | Cache Go, npm, pnpm, Yarn, pip, uv, NuGet, Gradle, Cargo; shader cache; bộ cài cập nhật; cache Windows Update; Thùng rác quá 30 ngày; phiên bản cũ; bản build |

| Mức | Ý nghĩa | Mặc định |
|---|---|---|
| `safe` | Mất đi thì tự tạo lại, không mất dữ liệu | Tick sẵn, được phép tự động |
| `review` | Có thể cần lại, hoặc phải cài lại | Không tick, không bao giờ tự động |

### Lợi ích chính

- ✅ **Không đếm sai**: không đi qua junction, trừ hardlink dùng chung ở quy tắc bản build.
- ✅ **Có lý do**: mỗi mục có `what` (là gì) và `effect` (xoá thì sao).

## 3. Triển khai kỹ thuật

### Kiến trúc

```mermaid
flowchart TD
    subgraph UI[Svelte trong WebView2]
        L[Danh sách mục]
    end
    subgraph App[Tiến trình Go]
        S[service.App]
        C[scan.Scanner]
        R[rules.Catalog]
        G[guard.Guard]
    end
    subgraph FS[Hệ thống]
        D[(Ổ đĩa)]
        P[Danh sách tiến trình]
    end
    L -->|StartScan| S --> C
    C --> R
    C --> G
    C -->|chỉ đọc| D
    C --> P
    S -->|scan:item| L
```

### Kiểu quy tắc

| `Mode` | Đơn vị xoá | Ví dụ |
|---|---|---|
| `children` | Từng con trực tiếp của gốc, xét tuổi cả cây | `%LOCALAPPDATA%\Temp` |
| `dir` | Nguyên thư mục khớp mẫu | `...\User Data\*\Cache` |
| `files` | Từng file, xét tuổi từng file | `%LOCALAPPDATA%\go-build` |
| `recycle` | Cặp `$I`/`$R` trong Thùng rác | `C:\$Recycle.Bin\<SID>` |
| `oldversions` | Thư mục phiên bản không mới nhất | `Postman\app-*` |
| `cargo` | Thư mục con trung gian của `target` | xem đề xuất 6 |

**Tuổi của cây** là giá trị lớn nhất của giờ sửa và giờ tạo trên mọi file, thư mục bên trong. Phải xét giờ tạo vì file giải nén giữ giờ sửa cũ. Với `children`, giờ thay đổi (`ChangeTime` của NTFS) của chính đơn vị cũng được tính: chuyển một thư mục cũ vào Temp giữ nguyên giờ tạo và giờ sửa, chỉ mốc này nhảy.

**Cache phải nhất quán**: npm, pip và uv được xoá trọn cả cache, Yarn theo từng gói, vì chỉ mục và nội dung lệch nhau sẽ làm lần cài sau lỗi. `pnpm-cache\dlx` không phải cache mà là chương trình đang dùng, nên không đụng.

**Thùng rác**: chỉ thư mục mang SID của người đang dùng, kể cả khi chạy quyền quản trị.

**Phiên bản cũ**: bản mới nhất phải có file exe chính bằng ít nhất nửa bản cũ, nếu không thì coi là cập nhật hỏng và giữ hết.

**Bộ cài cập nhật**: trong `*-updater` chỉ nhận `installer.exe` và `pending\*` khi có `update-info.json`.

## 4. API nội bộ

Các hàm Go được Wails bind cho giao diện, không mở cổng mạng.

#### `StartScan() error`

**Mục đích**: bắt đầu một lượt quét. Trả về ngay, kết quả đi qua sự kiện.

**Sự kiện** `scan:item`:

```json
{ "id": "user-temp", "bytes": 1650000000, "count": 3292, "blockedBy": "", "needsAdmin": false, "partial": false }
```

**Lỗi**: `busy` khi đang quét hoặc đang dọn.

#### `GetUnits(ruleId string) UnitPage`

**Mục đích**: 200 đơn vị lớn nhất của một mục, kèm tổng số.

## 5. Luồng dữ liệu

### 5.1 Luồng quét

```mermaid
sequenceDiagram
    autonumber
    participant U as Giao diện
    participant S as service.App
    participant C as Scanner
    participant D as Ổ đĩa
    U->>S: StartScan()
    alt Đang bận
        S-->>U: busy
    else Rảnh
        S->>C: Scan(ctx, rules)
        loop Mỗi quy tắc, tối đa 6 luồng
            C->>D: Liệt kê, đo
            D-->>C: Kích thước, thời gian
            C-->>U: scan:item
        end
        C-->>U: scan:done
    end
```

## 6. Bảo mật

### 6.1 Quyền

- **Chạy quyền thường**: manifest `asInvoker`. Mục cần quản trị vẫn hiện, kèm nút mở lại bằng quyền quản trị.

### 6.2 Dữ liệu

- **Phạm vi đọc**: chỉ tên, kích thước và thời gian. Không đọc nội dung file, trừ file `$I` của Thùng rác.
- **Không gửi mạng**: không có lệnh gọi mạng nào.

### 6.3 Xử lý lỗi

- **Không đọc được**: đánh dấu `partial`, giao diện ghi "đo chưa đủ". Đơn vị đo chưa đủ thì không được đề nghị xoá.

## 7. Cấu hình

```json
{ "tempAgeDays": 3, "drivesOff": [], "exclusions": [] }
```

`tempAgeDays` mặc định 3: trên máy này ngưỡng 3 ngày thu được khoảng 1,5 GB, ngưỡng 7 ngày gần như bằng 0.

## 8. Triển khai

### 8.1 Phát hành

1. **Build** `CleanAll.exe` bằng `build.ps1`.
2. **Kiểm** bằng `CleanAll.exe --scan`, so với số đo độc lập.

### 8.2 Rollback

Bộ quét chỉ đọc. Gỡ quy tắc sai khỏi danh mục rồi build lại, không có dữ liệu nào cần khôi phục.

## 9. Giám sát và log

- **Info**: số mục, tổng dung lượng, thời gian quét.
- **Error**: đường dẫn không đọc được và mã lỗi Windows.

## 10. Chất lượng mã

- ✅ **Tách lớp**: `rules` khai báo, `scan` đo, `guard` kiểm tra đường dẫn.
- ✅ **Testing**: cây thư mục giả có junction, file mới lẫn cũ, giờ tạo mới nhưng giờ sửa cũ.
- ✅ **Kiểm danh mục**: test bắt buộc mọi quy tắc có `what`, `effect`, nhịp và mức.

## 11. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Ứng dụng đổi chỗ để dữ liệu thật vào thư mục cache | Cao | Thấp | Chỉ dùng tên thư mục cache chuẩn của Chromium/công cụ, không đoán theo chữ "cache" |
| Temp chứa thứ người dùng đang cần | Cao | Trung bình | Xét tuổi cả cây, bỏ qua `claude`, cho phép loại trừ |
| Quét chậm trên ổ nhiều file | Thấp | Trung bình | Song song, hiện dần, huỷ được |

## 12. Tham khảo

- [CleanerML - BleachBit](https://docs.bleachbit.org/cml/cleanerml.html)
- [Mole README](https://raw.githubusercontent.com/tw93/Mole/main/README.md)
- [Storage Sense - Microsoft Learn](https://learn.microsoft.com/windows/configuration/storage/storage-sense)
