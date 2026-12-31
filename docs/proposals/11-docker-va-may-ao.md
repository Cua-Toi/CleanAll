# Docker và máy ảo điện thoại - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. Luồng dữ liệu](#4-luồng-dữ-liệu) | [5. Bảo mật](#5-bảo-mật) | [6. Triển khai](#6-triển-khai) | [7. Chất lượng](#7-chất-lượng-mã) | [8. Rủi ro](#8-rủi-ro-và-giảm-thiểu) | [9. Tham khảo](#9-tham-khảo)

Bỏ mục Giám sát và Cấu hình của template vì dùng chung nhật ký với đề xuất 5 và không thêm cài đặt.

## Tóm tắt

Trang Quét sâu có thêm nhóm "Docker và máy ảo điện thoại". Nhóm này liệt kê container, image, volume, build cache, simulator iOS và máy ảo Android không dùng quá 10 ngày, cùng file `CoreSimulator.log`. Người dùng tự chọn; mọi thứ trong nhóm bị xoá hẳn.

**Độ ưu tiên**: Cao

**Tác động dự kiến**: trên máy Mac khảo sát, riêng `CoreSimulator.log` là 23,2 GB, máy ảo iOS 26,7 GB, máy ảo và ảnh hệ điều hành Android 18,8 GB. Docker chiếm 127,8 GB, phần bỏ được chưa đo vì Docker đang tắt.

## 1. Vấn đề

### Hiện trạng

- **Docker là một khối kín**: Quét sâu chỉ thấy một file `Docker.raw`, không biết bên trong có gì bỏ được.
- **Thư mục của công cụ bị bỏ qua**: `.android`, `Library` và SDK nằm ngoài phạm vi đi của Quét sâu.
- **`CoreSimulator.log` không bao giờ "cũ"**: dịch vụ của Xcode ghi vào nó liên tục và giữ nó luôn mở, nên quy tắc theo ngày không bắt được, còn xoá file thì chưa trả lại chỗ trống.

### Yêu cầu

1. Phải liệt kê từng container, image, volume, build cache, runtime và máy ảo không dùng quá 10 ngày.
2. Phải nói rõ mốc "dùng lần cuối" được suy ra từ đâu, nhất là khi công cụ không ghi lại.
3. Thứ có thể chứa dữ liệu riêng không bao giờ nằm trong nút chọn nhanh.
4. Không bao giờ ép xoá thứ đang được dùng, và không bao giờ đụng tới Docker ở máy khác.
5. Không tự khởi động Docker, simulator hay emulator.

## 2. Tổng quan giải pháp

| Mục | Mốc dùng lần cuối | Cách xoá | Chọn nhanh |
|---|---|---|---|
| Container đã dừng | `FinishedAt`, `StartedAt`, `Created` | Engine API, không `force`, giữ volume | Không |
| Image | Lần tải về hoặc build (`LastTagTime`) và mọi container còn dùng nó | Engine API, không `force` | Chỉ image build ra đã mất tên, không phải từ `docker commit` |
| Volume | Ngày tạo và container còn gắn nó. Docker không ghi lần dùng cuối | Engine API, không `force` | Không |
| Build cache | `LastUsedAt` | `POST /build/prune`, `until=240h` | Có |
| Runtime iOS | `lastUsedAt` và mọi máy ảo dùng nó | `simctl runtime delete` | Có |
| Máy ảo iOS | Mốc muộn nhất giữa `lastBootedAt`, `device.plist` và thư mục nhật ký | `simctl delete` | Không |
| `CoreSimulator.log`, từ 10 MB | Không xét | Làm rỗng file | Có |
| Máy ảo Android | File mới nhất trong thư mục `.avd` | Xoá thư mục và file `.ini` | Không |
| Ảnh hệ điều hành Android | File mới nhất và mọi máy ảo dùng nó | Xoá thư mục | Có, khi không máy ảo nào cần |

Image còn image con dựng trên nó thì không hiện, vì Docker nhận lệnh xoá nhưng chỉ gỡ mất tên. Image và volume còn được một container đã dừng lâu dùng tới thì vẫn hiện. Chọn nó là chọn luôn container đó.

Docker và Android có trên cả Windows và macOS. Phần iOS chỉ có trên macOS.

### Lợi ích chính

- ✅ **Thấy bên trong Docker** thay vì một khối trăm GB.
- ✅ **Không mất dữ liệu vì đoán**: thứ không biết chắc thì nói là không biết.

## 3. Triển khai kỹ thuật

```mermaid
flowchart TD
    D[deep.Run] --> T[tools.Find]
    D --> A[Máy ảo Android]
    T --> E[Docker Engine API qua socket của máy]
    T --> S[simctl]
    C[clean.Run] --> R[tools.Remove]
    R --> E
    R --> S
    C --> G[guard.Check, artifact]
    A --> G
```

- **Docker**: gọi thẳng Engine API `v1.44` qua Unix socket hoặc named pipe, vì `docker` in dung lượng dạng chữ và có thể đang trỏ tới máy khác.
- **simctl**: chạy đúng file trong Xcode mà `xcode-select -p` trả về. Gọi `xcrun` khi chưa có Xcode sẽ làm macOS hiện hộp cài đặt.
- **Android**: dùng chung lớp nhận dạng, khoá và sổ dọn dở với bản build.

## 4. Luồng dữ liệu

```mermaid
sequenceDiagram
    autonumber
    participant U as Người dùng
    participant D as deep
    participant T as tools
    participant X as Docker, simctl
    U->>D: Quét toàn bộ
    D->>T: Find
    T->>X: Hỏi danh sách, chỉ đọc
    X-->>U: Các mục quá 10 ngày
    U->>T: Chọn, xác nhận (qua clean)
    T->>X: Hỏi lại trạng thái của từng mục
    T->>X: Xoá, không ép
    X-->>U: Kết quả, hoặc lý do giữ lại
```

## 5. Bảo mật

- **Chỉ Docker của máy này**: danh sách socket cố định, không đọc `DOCKER_HOST` hay context.
- **Hỏi lại trước khi xoá**: container vừa chạy, image vừa tải lại, volume vừa tạo lại thì được giữ.
- **Mã định danh được kiểm tra** trước khi đưa vào lệnh hay đường dẫn.
- **Chế độ thử** không bao giờ nối tới Docker hay simctl thật.

## 6. Triển khai

Phát hành ở bản 1.2.

**Rollback**: image, runtime và ảnh hệ điều hành tải lại được. Volume, container và máy ảo đã xoá thì không khôi phục được.

## 7. Chất lượng mã

- ✅ **Testing**: Docker giả qua HTTP và named pipe thật; dữ liệu `simctl` lấy từ máy thật đã ẩn danh; thứ vừa được dùng lại giữa lúc quét và lúc xoá.

## 8. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Volume của dự án vừa `docker compose down` trông như không ai dùng | Cao | Cao | Nói rõ không biết lần dùng cuối, không chọn nhanh, cảnh báo đỏ trong hộp xác nhận |
| Image tự build mà không còn Dockerfile | Trung bình | Trung bình | Không chọn nhanh image có tên |
| Ổ ảo của Docker trên Windows không tự nhỏ lại | Trung bình | Cao | Nói rõ sau khi dọn |

## 9. Tham khảo

- [Docker Engine API](https://docs.docker.com/reference/api/engine/)
- [Android Emulator: thư mục AVD](https://developer.android.com/studio/run/emulator-commandline)
