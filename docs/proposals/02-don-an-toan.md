# Dọn an toàn - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. API](#4-api-nội-bộ) | [5. Luồng dữ liệu](#5-luồng-dữ-liệu) | [6. Bảo mật](#6-bảo-mật) | [7. Cấu hình](#7-cấu-hình) | [8. Triển khai](#8-triển-khai) | [9. Log](#9-giám-sát-và-log) | [10. Chất lượng](#10-chất-lượng-mã) | [11. Rủi ro](#11-rủi-ro-và-giảm-thiểu) | [12. Tham khảo](#12-tham-khảo)

## Tóm tắt

Tài liệu đề xuất bộ máy xoá có kiểm tra lại ngay trước từng lần xoá, thay cho xoá tay hoặc `rm -r`. Mục đang được dùng thì bỏ qua nguyên vẹn. Bị ngắt giữa chừng thì lần sau xoá nốt phần dở.

**Độ ưu tiên**: Cao (sai ở đây là mất dữ liệu)

**Tác động dự kiến**: loại bỏ rủi ro xoá nhầm qua junction, xoá file đang mở và xoá thứ vừa được dùng lại.

## 1. Vấn đề

### Hiện trạng

- **Trạng thái đổi liên tục**: trong lúc khảo sát, một phiên khác xoá 22 GB và một `cargo build` đang chạy trong thư mục định dọn.
- **Xoá dở**: xoá đệ quy dừng giữa chừng khi gặp file khoá, để lại cache hỏng.

### Ảnh hưởng

- 🔒 **Mất dữ liệu**: đi theo junction có thể xoá sang ổ khác.
- ⏱️ **Hỏng công việc**: xoá mã nguồn crate khi `cargo` chạy làm lỗi build.

### Yêu cầu

1. Ứng dụng chỉ được xoá đơn vị thuộc lần quét gần nhất và quy tắc người dùng đã chọn.
2. Ứng dụng phải kiểm tra lại đường dẫn, tuổi và tiến trình ngay trước khi xoá.
3. Ứng dụng không được đi qua junction hay symlink.
4. Người dùng phải huỷ được giữa chừng.
5. Kết quả phải nêu đúng số đã xoá, số bỏ qua và lý do.

## 2. Tổng quan giải pháp

### Giải pháp đề xuất

1. **Nhận** danh sách `ruleId` và `scanId`.
2. **Kiểm tra** khoá liên tiến trình, tiến trình đang chạy (hỏi lại mỗi 1,5 giây), đường dẫn và tuổi.
3. **Hỏi Windows** từng file có xoá được ngay lúc này không: mở độc quyền, đánh dấu xoá rồi gỡ dấu liền. Cách này lộ ra cả exe đang chạy, DLL đã nạp và file ánh xạ bộ nhớ dù không còn handle nào. Có file đang dùng thì bỏ qua nguyên vẹn. Bước này bắt buộc vì Windows vẫn cho đổi tên thư mục chứa chương trình đang chạy.
4. **Đổi tên** thư mục thành `.cleanall-<pid>-<n>` cùng chỗ, sau khi đã ghi vào sổ `dang-do.jsonl`. File đơn thì được mở độc quyền rồi xoá qua chính handle đó. Có file đang mở bên trong thì Windows từ chối, coi như đang dùng và bỏ qua nguyên vẹn.
5. **Xoá** thư mục đã đổi tên. Đơn vị đã biến mất từ trước thì chỉ ghi log, không tính là được giữ lại.
6. **Ghi** từng đơn vị và từng file bên trong vào log. Không ghi được thì dừng dọn.

File còn hardlink ở nơi khác cũng được giữ (trừ kho gói dùng chung, bản build Rust và Thùng rác), vì khi đó Windows không cho biết file có đang được nạp hay không, và xoá một liên kết cũng không lấy lại được chỗ.

**Giới hạn đã biết**: nếu CleanAll bị giết đúng giữa lúc đánh dấu và gỡ dấu (vài chục micro giây mỗi file), Windows sẽ xoá đúng một file đang được hỏi. File đó đã qua mọi điều kiện khác nhưng không có trong nhật ký.

Thư mục có Unix socket hoặc tên file đặc biệt như `nul` thì luôn được giữ, vì không có cách chắc chắn để biết còn ai dùng.

### Lợi ích chính

- ✅ **Không xoá dở**: đổi tên là một thao tác nguyên tử, và chỉ làm khi chắc chắn không ai dùng file nào bên trong.
- ✅ **Không cần đóng hết ứng dụng**: chỉ mục của ứng dụng đang mở bị giữ lại.

## 3. Triển khai kỹ thuật

### Kiến trúc

```mermaid
flowchart TD
    subgraph Vao[Đầu vào]
        U[Giao diện]
        A[CleanAll --auto]
    end
    subgraph Engine[Bộ máy dọn]
        K[lock.Acquire]
        C[clean.Cleaner]
        G[guard.Check]
        H[history.Log]
    end
    D[(Ổ đĩa)]
    U --> K
    A --> K
    K --> C --> G
    G -->|đạt| D
    G -->|không đạt| H
    C --> H
```

### Các lớp kiểm tra của `guard.Check`

1. Đường dẫn tuyệt đối, đã chuẩn hoá, không có `..`, không có thành phần kết thúc bằng dấu chấm hay dấu cách (Win32 tự bỏ chúng nên sẽ trỏ sang tên khác).
2. Nằm **trong** gốc của quy tắc và không phải chính gốc đó, trừ `dir`.
3. Không trùng, không chứa đường dẫn được bảo vệ: gốc ổ, `Windows`, `Program Files`, hồ sơ người dùng, `AppData`, `Local`, `Roaming`, `ProgramData`.
4. Không nằm trong Desktop, Documents, Downloads, Pictures, Music, Videos, OneDrive, `.ssh`; riêng quy tắc `cargo` được phép.
5. Không chạm danh sách loại trừ, theo cả hai chiều chứa và bị chứa.
6. Bản thân đơn vị và mọi thư mục từ gốc xuống nó không phải reparse point.
7. Nơi thật của đường dẫn (`GetFinalPathNameByHandle`) cũng phải qua bước 3 đến 5. Mục loại trừ chọn qua junction được so theo cả nơi thật.

## 4. API nội bộ

#### `StartClean(scanId string, ruleIds []string) error`

**Mục đích**: dọn các mục đã chọn của đúng lần quét đó.

**Lỗi**:

- `stale`: `scanId` không còn là lần quét gần nhất.
- `busy`: tiến trình CleanAll khác đang dọn.
- `config`: không đọc được cài đặt, nên không biết danh sách loại trừ. Từ chối dọn.

**Sự kiện** `clean:progress` và `clean:done`:

```json
{ "runId": "20261231-190000", "bytes": 4200000000, "count": 8123, "cancelled": false,
  "items": [{ "id": "go-build", "bytes": 2430000000, "count": 22092, "skipped": 3, "reason": "Đang được dùng" }] }
```

#### `CancelJob()`

**Mục đích**: dừng sau đơn vị hiện tại. Phần đã xoá không khôi phục được.

## 5. Luồng dữ liệu

### 5.1 Luồng dọn

```mermaid
sequenceDiagram
    autonumber
    participant U as Giao diện
    participant C as Cleaner
    participant G as Guard
    participant D as Ổ đĩa
    U->>C: StartClean(scanId, ruleIds)
    C->>C: Lấy khoá, đọc cài đặt
    loop Mỗi đơn vị
        C->>G: Check(đường dẫn, tuổi, tiến trình)
        alt Không đạt
            G-->>C: Lý do, bỏ qua
        else Đạt
            C->>D: Đổi tên
            alt Đang được mở
                D-->>C: Từ chối, bỏ qua nguyên vẹn
            else
                C->>D: Xoá
            end
        end
        C-->>U: clean:progress
    end
    C-->>U: clean:done
```

## 6. Bảo mật

### 6.1 Tấn công bằng junction

- **CWE-1386**: tiến trình quyền cao xoá trong thư mục người thường ghi được có thể bị lừa sang chỗ khác. Vì vậy tác vụ theo lịch luôn chạy quyền thường, và mỗi đơn vị được kiểm tra reparse point ngay trước khi xoá.
- **Giới hạn đã biết**: kiểm tra theo đường dẫn vẫn có khe thời gian rất ngắn giữa kiểm tra và xoá.

### 6.2 Phạm vi xoá

- **Xoá vĩnh viễn**: không qua Thùng rác, vì chuyển vào đó thì không lấy lại được dung lượng. Giao diện nói rõ điều này cạnh nút Dọn và mặc định hỏi lại trước mỗi lần dọn tay.
- **Đổi danh sách loại trừ khi đang dọn**: bị từ chối, để không lượt nào chạy với danh sách cũ.
- **Audit Trail**: mỗi lượt có một file log liệt kê từng đường dẫn.

### 6.3 Xử lý lỗi

- **Đang dùng, bị từ chối**: bỏ qua, không thử lại, không tắt ứng dụng của người dùng.
- **Mất điện hoặc đóng ứng dụng giữa chừng**: `dang-do.jsonl` ghi các thư mục đã đổi tên, `dang-chay.json` ghi lượt đang chạy. Lần mở hoặc lần dọn sau xoá nốt phần dở, ghi tiếp vào nhật ký của lượt đó và thêm nó vào lịch sử, kèm ghi chú là bị ngắt.
- **Đóng cửa sổ khi đang dọn**: đợi đơn vị hiện tại tối đa 3 giây rồi để phần còn lại cho sổ dọn dở.
- **Không đọc được danh sách tiến trình**: giữ lại toàn bộ mục, vì có thể ứng dụng đang mở.
- **Ổ đầy**: file log giữ chỗ 4 MB trước khi xoá, thiếu chỗ thì lùi về 512 KB rồi 64 KB. Không giữ được 64 KB thì không xoá gì và báo cho người dùng.

## 7. Cấu hình

Dùng `exclusions` và `tempAgeDays` ở đề xuất 5. Không có tuỳ chọn tắt các lớp kiểm tra.

## 8. Triển khai

1. **Chạy** toàn bộ test trên thư mục giả.
2. **Dọn thử** trên một hồ sơ giả (biến `CLEANALL_SANDBOX`) trước khi dọn máy thật.

### Rollback

Dừng dùng bản lỗi và tắt lịch. **File đã xoá không khôi phục được**; log cho biết chính xác đã mất gì.

## 9. Giám sát và log

- **Info**: `Đã xoá <dung lượng> <đường dẫn>`, sau đó là `gồm <dung lượng> <file>` cho từng file bên trong thư mục.
- **Error**: `Giữ lại <lý do> <đường dẫn>`.
- **Chỉ số**: dung lượng đã xoá, số bỏ qua theo lý do, dung lượng trống trước và sau.

## 10. Chất lượng mã

- ✅ **Một cửa xoá**: chỉ package `clean` được gọi hàm xoá. Test quét mã nguồn để giữ quy tắc này.
- ✅ **Testing**: junction trong đơn vị, đơn vị bị thay bằng junction sau khi quét, file đang mở (đơn lẻ và trong thư mục), file read-only, loại trừ, huỷ và bị ngắt giữa chừng, ứng dụng mở lên giữa lúc dọn, không ghi được log, file cũ vừa được chuyển vào Temp.

## 11. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Quy tắc sai xoá dữ liệu thật | Cao | Thấp | `guard`, danh mục cố định, xem trước đường dẫn |
| Ứng dụng mở lên giữa lúc dọn | Trung bình | Trung bình | Kiểm tra tiến trình lại mỗi 1,5 giây, đổi tên trước khi xoá |
| Hai tiến trình cùng dọn | Trung bình | Thấp | Mutex có tên |

## 12. Tham khảo

- [CWE-1386: Insecure Operation on Windows Junction](https://cwe.mitre.org/data/definitions/1386.html)
- [RedirectionGuard - MSRC](https://www.microsoft.com/en-us/msrc/blog/2025/06/redirectionguard-mitigating-unsafe-junction-traversal-in-windows)
- [Mole SECURITY_AUDIT](https://raw.githubusercontent.com/tw93/Mole/main/SECURITY_AUDIT.md)
- [Clean Up the WinSxS Folder](https://learn.microsoft.com/en-us/windows-hardware/manufacture/desktop/clean-up-the-winsxs-folder)
