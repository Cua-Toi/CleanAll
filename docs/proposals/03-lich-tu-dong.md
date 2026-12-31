# Lịch tự động - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. API](#4-api-nội-bộ) | [5. Luồng dữ liệu](#5-luồng-dữ-liệu) | [6. Bảo mật](#6-bảo-mật) | [7. Cấu hình](#7-cấu-hình) | [8. Triển khai](#8-triển-khai) | [9. Log](#9-giám-sát-và-log) | [10. Chất lượng](#10-chất-lượng-mã) | [11. Rủi ro](#11-rủi-ro-và-giảm-thiểu) | [12. Tham khảo](#12-tham-khảo)

## Tóm tắt

Tài liệu đề xuất ba lịch dọn độc lập (ngày, tuần, tháng) chạy bằng Task Scheduler, thay cho việc nhớ dọn tay. Đến giờ, Windows mở `CleanAll.exe --auto <nhịp>` không cửa sổ, dọn mục an toàn, ghi lịch sử rồi thoát.

**Độ ưu tiên**: Cao (yêu cầu trực tiếp của người dùng)

**Tác động dự kiến**: ổ đĩa không đầy lại vì quên dọn.

## 1. Vấn đề

### Hiện trạng

- **Dọn khi đã muộn**: chỉ dọn lúc ổ còn 0,3 GB.
- **Storage Sense**: chỉ xử lý ổ hệ thống, không biết cache của Go, npm hay Zalo.

### Ảnh hưởng

- ⏱️ **Gián đoạn**: build và cập nhật lỗi khi hết chỗ.
- 📈 **Tích tụ**: `go-build` có 2,4 GB sau một thời gian dùng.

### Yêu cầu

1. Người dùng phải bật, tắt và đặt giờ riêng cho từng nhịp.
2. Lịch chỉ được dọn mục mức `safe` mà người dùng cho phép.
3. Máy tắt đúng giờ hẹn thì phải chạy bù.
4. Người dùng phải biết lần chạy gần nhất ra sao và lần tới khi nào.

## 2. Tổng quan giải pháp

### Giải pháp đề xuất

1. **Nhận** cấu hình lịch từ giao diện.
2. **Kiểm tra** giờ, thứ, ngày (1-28 để tháng nào cũng có).
3. **Đăng ký** tác vụ `\CleanAll\Daily`, `\CleanAll\Weekly`, `\CleanAll\Monthly`.
4. **Đọc lại** từ Task Scheduler để xác nhận rồi mới báo đã lưu.

### Lợi ích chính

- ✅ **Không chạy nền**: không tốn RAM giữa các lần dọn.
- ✅ **Có điều kiện**: tuỳ chọn chỉ dọn khi ổ hệ thống còn dưới một mức GB.

## 3. Triển khai kỹ thuật

### Kiến trúc

```mermaid
flowchart TD
    subgraph UI[Giao diện]
        F[Trang Lịch tự động]
    end
    subgraph App[CleanAll.exe]
        S[schedule.Apply]
        R[auto.Run]
    end
    subgraph Win[Windows]
        T[Task Scheduler]
        N[Thông báo]
    end
    F --> S -->|schtasks /Create /XML| T
    T -->|--auto daily| R
    R --> N
    R --> H[(history.jsonl)]
```

### Thiết lập tác vụ

| Thuộc tính | Giá trị | Lý do |
|---|---|---|
| `StartWhenAvailable` | `true` | Mặc định là `false`; cần để chạy bù |
| `DisallowStartIfOnBatteries` | `false` | Mặc định là `true`, laptop chạy pin sẽ không bao giờ dọn |
| `StopIfGoingOnBatteries` | `false` | Tránh dừng giữa chừng |
| `MultipleInstancesPolicy` | `IgnoreNew` | Không chạy chồng |
| `ExecutionTimeLimit` | `PT1H` | Chặn treo |
| `LogonType` / `RunLevel` | `InteractiveToken` / `LeastPrivilege` | Không lưu mật khẩu, không nâng quyền |

## 4. API nội bộ

#### `SaveSchedule(s Schedule) (ScheduleState, error)`

**Mục đích**: ghi cấu hình, đồng bộ tác vụ và trả về trạng thái thật từ Windows.

**Lỗi**:

- `invalid`: giờ, thứ hoặc ngày ngoài khoảng.
- `scheduler`: Task Scheduler từ chối. Cấu hình cũ được giữ nguyên.

#### Dòng lệnh `CleanAll.exe --auto daily|weekly|monthly`

Nhịp đang tắt trong cài đặt thì thoát ngay, kể cả khi tác vụ còn sót trong Windows.

**Mã thoát**: `0` xong, `2` tham số sai, `3` đang bận, `4` không đọc được cấu hình, `5` lỗi khi dọn.

## 5. Luồng dữ liệu

### 5.1 Luồng chạy theo lịch

```mermaid
sequenceDiagram
    autonumber
    participant T as Task Scheduler
    participant A as CleanAll --auto
    participant E as Quét và dọn
    participant H as Lịch sử
    T->>A: Mở đúng giờ hoặc chạy bù
    A->>A: Đọc cấu hình, lấy khoá
    alt Ổ còn nhiều chỗ hơn ngưỡng
        A->>H: Ghi "chưa cần dọn"
    else
        A->>E: Quét và dọn mục safe của nhịp
        E-->>A: Tổng kết
        A->>H: Ghi lượt chạy
        A->>A: Hiện thông báo nếu dọn được
    end
```

## 6. Bảo mật

- **Không nâng quyền**: exe nằm ở nơi người dùng ghi được, nên tác vụ quyền cao sẽ là lỗ hổng leo quyền. Mục cần quản trị bị bỏ qua khi chạy tự động.
- **Tham số cố định**: chỉ nhận ba giá trị nhịp.
- **Audit Trail**: lượt tự động ghi cùng lịch sử, có nhãn riêng.

## 7. Cấu hình

```json
{ "schedule": {
  "daily":   { "enabled": false, "time": "12:30" },
  "weekly":  { "enabled": false, "time": "12:45", "weekday": 1 },
  "monthly": { "enabled": false, "time": "13:00", "day": 1 },
  "onlyBelowGB": 0, "notify": true },
  "autoOff": ["shader-cache"] }
```

Mặc định tắt cả ba. Giờ gợi ý là buổi trưa vì máy thường bật.

## 8. Triển khai

1. **Bật** một lịch, kiểm `schtasks /Query /TN \CleanAll\Daily /XML`.
2. **Chạy thử** bằng `schtasks /Run`, kiểm lịch sử.

### Rollback

1. Tắt cả ba công tắc, tác vụ bị xoá khỏi Windows.
2. Nếu ứng dụng không mở được: xoá thư mục `CleanAll` trong Task Scheduler.

Khi exe bị chuyển chỗ, lần mở kế tiếp ứng dụng phát hiện đường dẫn cũ và đăng ký lại.

## 9. Giám sát và log

- **Info**: nhịp, dung lượng, lý do bỏ qua.
- **Cảnh báo trên giao diện**: tác vụ mất hoặc trỏ sai exe. Exe được nhận ra bằng dấu băm trong `Documentation` của tác vụ, vì `schtasks` làm hỏng đường dẫn có dấu tiếng Việt.
- **Lịch chạy mà không dọn được**: thêm một dòng "Không dọn được" kèm lý do vào lịch sử.
- **Chạy bù cùng lúc**: máy bật lại sau khi lỡ cả ba lịch thì lượt sau chờ lượt trước, tối đa 30 phút.
- **Chế độ thử**: tác vụ mang theo `--thu <thư mục giả>`, nên không bao giờ dọn máy thật.
- **Xem trước**: trang Lịch cho biết mỗi nhịp sẽ dọn bao nhiêu nếu chạy ngay, dựa trên lần quét gần nhất, kèm nút xem và dọn ngay.

## 10. Chất lượng mã

- ✅ **XML thuần**: hàm tạo XML không phụ thuộc hệ thống, test bằng so khớp.
- ✅ **Testing**: tích hợp với tên thư mục tác vụ riêng `\CleanAllTest`, tạo xong xoá ngay.

## 11. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Ứng dụng luôn mở nên cache không bao giờ được dọn | Thấp | Cao | Ghi rõ lý do trong lịch sử |
| Người dùng xoá hoặc chuyển exe | Trung bình | Trung bình | Phát hiện khi mở, đăng ký lại |
| Chính sách công ty chặn tạo tác vụ | Trung bình | Thấp | Báo lỗi nguyên văn, giữ cấu hình cũ |

## 12. Tham khảo

- [settingsType - Task Scheduler](https://learn.microsoft.com/en-us/windows/win32/taskschd/taskschedulerschema-settingstype-complextype)
- [Storage Sense](https://learn.microsoft.com/windows/configuration/storage/storage-sense)
