# Bản macOS - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. Luồng dữ liệu](#4-luồng-dữ-liệu) | [5. Bảo mật](#5-bảo-mật) | [6. Cấu hình](#6-cấu-hình) | [7. Triển khai](#7-triển-khai) | [8. Chất lượng](#8-chất-lượng-mã) | [9. Rủi ro](#9-rủi-ro-và-giảm-thiểu) | [10. Tham khảo](#10-tham-khảo)

Bỏ mục API và Giám sát của template vì dùng chung với các đề xuất khác.

## Tóm tắt

Tài liệu đề xuất đưa CleanAll lên macOS 12 trở lên từ cùng một mã nguồn. Giao diện, cài đặt, lịch sử và nguyên tắc an toàn giữ nguyên; danh mục rác, cách nhận biết file đang dùng và cách đặt lịch được viết riêng.

**Độ ưu tiên**: Cao

**Tác động dự kiến**: người dùng Mac có cùng trải nghiệm và cùng mức an toàn.

## 1. Vấn đề

### Hiện trạng

- **Lớp hệ thống chỉ có cho Windows**: đường dẫn, khoá, tiến trình, lịch và Thùng rác.
- **macOS không khoá file đang mở**, nên cách "thử mở độc quyền" của đề xuất 2 không dùng được.

### Yêu cầu

1. Cùng một cam kết: không chứng minh được là an toàn thì không xoá.
2. Phải nhận ra file đang mở hoặc đang được ánh xạ bộ nhớ trước khi xoá.
3. Không làm bật hàng loạt hộp xin quyền khi vừa mở ứng dụng.
4. Lịch lỡ vì máy ngủ hoặc tắt vẫn được chạy bù.
5. Chạy trên cả chip Apple và Intel.

## 2. Tổng quan giải pháp

1. **Tách** `winfs` thành `osfs`, mỗi hệ điều hành một bộ file.
2. **Viết** danh mục riêng: `~/Library/Caches` theo từng ứng dụng, `~/Library/Logs`, Xcode `DerivedData`, Homebrew, npm, Go, Cargo, Thùng rác.
3. **Chụp** danh sách file đang mở bằng `lsof` trước khi dọn và làm mới trong lúc dọn. Không chụp được thì không xoá.
4. **Đặt lịch** bằng LaunchAgent trong `~/Library/LaunchAgents`.
5. **Đóng gói** `CleanAll.app` chạy cho cả hai loại chip.

### Lợi ích chính

- ✅ **Một mã nguồn**: sửa lỗi an toàn một lần cho cả hai hệ điều hành.
- ✅ **Chạy trên cả Apple silicon và Intel**: một file `.app` duy nhất, dựng trên máy Mac bằng `build-mac.sh`.

## 3. Triển khai kỹ thuật

```mermaid
flowchart TD
    UI[Giao diện chung] --> S[service]
    S --> R[rules_windows / rules_darwin]
    S --> C[clean chung]
    C --> P1[Windows: hỏi xoá qua handle]
    C --> P2[macOS: ảnh chụp lsof]
    S --> L1[Task Scheduler]
    S --> L2[launchd]
```

| Việc | Windows | macOS |
|---|---|---|
| File đang dùng | Đánh dấu xoá rồi gỡ | `lsof`, gồm cả file ánh xạ |
| Thời điểm chuyển tới | `ChangeTime` | `st_ctime` |
| Lịch | Task Scheduler | LaunchAgent, `StartCalendarInterval` và `RunAtLoad` |
| Chạy bù | `StartWhenAvailable` | launchd chạy bù sau khi ngủ; lỡ vì tắt máy thì so với lần chạy gần nhất lúc đăng nhập |
| Quyền cao hơn | Mở lại bằng quyền quản trị | Không dùng; chỉ dọn phần của người dùng |

## 4. Luồng dữ liệu

```mermaid
sequenceDiagram
    autonumber
    participant C as clean
    participant L as lsof
    participant F as Ổ đĩa
    C->>L: File nào đang mở?
    L-->>C: Danh sách đường dẫn
    C->>F: Đơn vị có file đang mở?
    alt Có
        C->>C: Giữ nguyên cả đơn vị
    else Không
        C->>F: Ghi sổ, đổi tên, xoá
    end
```

## 5. Bảo mật

- **Full Disk Access**: không bắt buộc. Thiếu quyền thì Thùng rác, Desktop, Tài liệu và Tải xuống không được quét; giao diện nói rõ và có nút mở đúng trang cài đặt hệ thống.
- **Thư mục của Apple**: cache `com.apple.*` bị cấm, trừ vài mục nêu đích danh.
- **Thùng rác trên exFAT, FAT**: bỏ qua, vì ổ không ghi lúc file được chuyển vào đó nên không biết đã đủ 30 ngày chưa.
- **`lsof` bị treo**: chạy với `-b` và dừng sau 30 giây. Không có danh sách thì dừng cả lượt dọn.
- **`lsof` chỉ thấy tiến trình của người dùng**: chấp nhận được vì chỉ dọn thư mục của chính người đó, kèm ngưỡng tuổi và chặn khi ứng dụng đang mở.

## 6. Cấu hình

Dữ liệu ứng dụng nằm ở `~/Library/Application Support/CleanAll`.

## 7. Triển khai

Phát hành cùng bản 1.1. Chưa có tài khoản Apple Developer thì ứng dụng chưa được công chứng; người dùng phải cho phép ở lần mở đầu.

**Rollback**: tắt lịch rồi kéo ứng dụng vào Thùng rác. LaunchAgent còn sót sẽ thoát ngay vì không còn file chạy.

## 8. Chất lượng mã

- ✅ **Testing**: chạy bộ test trên máy Mac thật, gồm file đang mở, file ánh xạ, symlink, lịch thật trong nhãn thử nghiệm.

## 9. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Ứng dụng mở file giữa lúc chụp và lúc xoá | Cao | Thấp | Làm mới ảnh chụp, ngưỡng tuổi, chặn theo ứng dụng |
| Gatekeeper chặn vì chưa công chứng | Trung bình | Cao | Hướng dẫn mở lần đầu; công chứng khi có tài khoản |
| Bản `purego` của Wails còn là thử nghiệm | Trung bình | Trung bình | Chỉ dùng để kiểm tra biên dịch từ Windows; bản phát hành dựng bằng CGO trên máy Mac |

## 10. Tham khảo

- [Scheduling Timed Jobs - Apple](https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/ScheduledJobs.html)
- [Mole SECURITY_AUDIT](https://raw.githubusercontent.com/tw93/Mole/main/SECURITY_AUDIT.md)
