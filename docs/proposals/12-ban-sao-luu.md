# Bản sao lưu - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. Luồng dữ liệu](#4-luồng-dữ-liệu) | [5. Bảo mật](#5-bảo-mật) | [6. Triển khai](#6-triển-khai) | [7. Chất lượng](#7-chất-lượng-mã) | [8. Rủi ro](#8-rủi-ro-và-giảm-thiểu)

Bỏ mục Giám sát, Cấu hình và Tham khảo của template vì dùng chung nhật ký với đề xuất 5, không thêm cài đặt và không dùng nguồn ngoài.

## Tóm tắt

Trang Quét sâu có thêm nhóm "Bản sao lưu": file và thư mục mang dấu hiệu là bản sao lưu, từ 5 MB, không xét ngày. Không mục nào được gợi ý sẵn. Thứ được chọn đi vào Thùng rác, trừ khi người dùng chọn xoá hẳn.

**Độ ưu tiên**: Cao

**Tác động dự kiến**: trên máy Windows khảo sát, một file `.tgz` 1,6 GB và một thư mục sao lưu 8,4 GB chưa từng hiện ra.

## 1. Vấn đề

### Hiện trạng

- **Thư mục tên bắt đầu bằng dấu chấm bị coi là của công cụ**: Quét sâu chỉ lấy nhật ký trong đó, nên bỏ qua cả thư mục như `.app-backups`.
- **Nhóm File lớn cần 500 MB và 180 ngày**: bản sao lưu mới tạo tuần trước không lọt vào.
- **Thư mục sao lưu chỉ được dùng để bảo vệ file trùng**: không nơi nào cho biết nó nặng bao nhiêu.

### Yêu cầu

1. Phải thấy file sao lưu ở mọi nơi được phép đi, kể cả trong thư mục bắt đầu bằng dấu chấm, và không phụ thuộc ngày.
2. Phải thấy cả thư mục sao lưu, mỗi bản một dòng.
3. Bản sao lưu có thể là bản duy nhất: không bao giờ nằm trong nút chọn nhanh, và phải nói rõ điều đó trước khi xoá.
4. Có nhiều bản cùng loại nằm cạnh nhau thì chỉ ra bản mới nhất.
5. Một file không được tính hai lần, và xoá thư mục sao lưu không được làm mất bản cuối cùng của một nhóm trùng.
6. Không đụng tới bản sao lưu do hệ điều hành quản lý, thư mục đồng bộ đám mây, phần mềm và game đã cài.

## 2. Tổng quan giải pháp

| Dấu hiệu | Thành một dòng |
|---|---|
| Tên file có `backup`, `bak`, `bkp`, `sao lưu`, hoặc đuôi `.old`, `.orig`, có thể kèm ngày | File đó |
| Đuôi của phần mềm sao lưu: `.bkf`, `.tib`, `.tibx`, `.vbk`, `.vib`, `.mrimg`, `.gho`, `.wbk`, `.fbk` | File đó |
| File nằm ngay trong thư mục mang tên sao lưu | File đó |
| Thư mục nằm ngay trong thư mục mang tên sao lưu | Cả thư mục con |
| Thư mục là bản chụp: `tên.bak`, `tên.old`, `tên.bak-20260101`, `backup-2026-01-01`; hoặc `tên-backup` nằm cạnh `tên` | Cả thư mục |
| Các file dưới 5 MB nằm lẻ trong thư mục mang tên sao lưu, cộng lại từ 5 MB | Một dòng chung. Thư mục chỉ gồm file nhỏ thì là một dòng của cả thư mục |
| Bản sao lưu iPhone, iPad trong `MobileSync/Backup` | Mỗi thiết bị một dòng, lấy tên từ `Info.plist` |

Trong một dự án, thư mục `backup` có thể là mã nguồn, nên ở đó chỉ lấy file nén và file xuất cơ sở dữ liệu.

File `.dll`, `.exe` và mảnh của phần mềm không bao giờ được coi là bản sao lưu. File đã thuộc nhóm Bộ cài, File trùng, File nén đã giải nén hay Nhật ký thì ở lại nhóm đó.

### Lợi ích chính

- ✅ **Thấy đủ**: bản sao lưu mới hay cũ, trong thư mục ẩn hay không, đều hiện ra.
- ✅ **Dễ chọn**: "Chọn các bản đã có bản mới hơn" chừa lại bản mới nhất của từng loạt.

## 3. Triển khai kỹ thuật

```mermaid
flowchart TB
  UI[Deep.svelte] --> S[service/deep.go]
  S --> D[deep: visit, sift]
  D --> B[deep/backup.go: nhận dạng, xếp loạt]
  S --> C[clean: hỏi lại, kiểm tra đang dùng]
  C --> R[bin: Thùng rác]
```

- **`internal/deep/backup.go`**: các mẫu tên, `series` để nối bản cũ với bản mới nhất, `phones` cho iPhone và iPad.
- **Bản mới hơn**: chỉ so những tên khác nhau đúng phần ngày. Cùng ngày, bản chia phần, bản nối tiếp, hoặc bản mới nhẹ hơn nửa bản cũ thì không kết luận.
- **`Item.Inside`**: ID của thư mục sao lưu chứa mục này. Giao diện và `chosen` không bao giờ dọn cả hai: chọn thư mục thì thôi chọn thứ bên trong, và ngược lại. Tổng dung lượng chỉ tính một lần.
- **`internal/bin`**: chuyển được cả thư mục. Trên Windows, thư mục có đường dẫn bên trong quá dài bị từ chối trước, vì Windows có thể xoá hẳn thay vì chuyển.
- **Thứ tự dọn**: bản sao lưu đi trước file trùng, bản cũ và file nén. Các quy tắc đó hỏi lại bản được giữ ngay trước khi xoá, nên bản vừa đi theo thư mục sao lưu sẽ khiến bản còn lại được giữ.

## 4. Luồng dữ liệu

```mermaid
sequenceDiagram
  participant U as Người dùng
  participant A as Quét sâu
  participant C as clean
  U->>A: 1. Quét
  A-->>U: 2. Danh sách, không chọn sẵn
  U->>A: 3. Chọn và xác nhận
  A->>C: 4. Mục đã chọn
  C->>C: 5. Đo lại, có thay đổi thì giữ
  C->>C: 6. Thử xem có file nào đang dùng
  C-->>U: 7. Vào Thùng rác
```

## 5. Bảo mật

- **Chỉ đọc khi quét**: đọc tên, dung lượng, ngày, và `Info.plist` của bản sao lưu iPhone để lấy tên máy. Không mở nội dung bản sao lưu.
- **Lớp bảo vệ cũ còn nguyên**: danh sách Luôn giữ lại chạm vào bất kỳ phần nào của thư mục thì cả thư mục được giữ.

## 6. Triển khai

1. **Nhận dạng** và test cho từng dấu hiệu, kể cả những thứ trông giống mà không phải.
2. **Dọn thư mục** qua Thùng rác và xoá hẳn, trong hộp cát.
3. **Giao diện**, tiếng Anh, tài liệu.
4. **Kiểm tra** bằng `--deep` chỉ đọc trên máy thật Windows và macOS.

**Rollback**: gỡ quy tắc `d-backup` là nhóm biến mất. Thứ đã vào Thùng rác lấy lại được; thứ đã xoá hẳn thì không.

## 7. Chất lượng mã

- 🧪 **Test**: thư mục chấm, bản mới tạo, dự án, phần mềm đã cài, thư mục đồng bộ, loạt nhiều bản, thứ nằm trong thư mục sao lưu, đường dẫn dài.
- 🔒 **`TestOnlyCleanDeletes`** vẫn đúng: chỉ `clean`, `store`, `bin` được xoá.

## 8. Rủi ro và giảm thiểu

| Rủi ro | Khả năng | Ảnh hưởng | Giảm thiểu |
|---|---|---|---|
| Xoá bản sao lưu duy nhất | Trung bình | Cao | Không gợi ý sẵn, cảnh báo đỏ trong hộp xác nhận, mặc định vào Thùng rác |
| Tên giống sao lưu nhưng là dữ liệu đang dùng | Trung bình | Cao | Bỏ qua phần mềm đã cài; ghi chú khi nằm trong thư mục của công cụ; giữ lại khi có file đang mở |
| Bản mới nhất bị nhận sai trong một loạt | Thấp | Trung bình | Tên và ngày sửa nói khác nhau thì không kết luận |
| Thư mục vào Thùng rác không trọn | Thấp | Cao | Thử từng file trước, hỏi chỗ trống và độ dài đường dẫn trước |
