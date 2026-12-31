# Quét sâu toàn bộ ổ cứng - Implementation Proposal

| | |
|---|---|
| **Document status** | DRAFT |
| **Document owner** | TBD: tên người phụ trách |

[Tóm tắt](#tóm-tắt) | [1. Vấn đề](#1-vấn-đề) | [2. Giải pháp](#2-tổng-quan-giải-pháp) | [3. Kỹ thuật](#3-triển-khai-kỹ-thuật) | [4. Luồng dữ liệu](#4-luồng-dữ-liệu) | [5. Bảo mật](#5-bảo-mật) | [6. Cấu hình](#6-cấu-hình) | [7. Triển khai](#7-triển-khai) | [8. Chất lượng](#8-chất-lượng-mã) | [9. Rủi ro](#9-rủi-ro-và-giảm-thiểu) | [10. Tham khảo](#10-tham-khảo)

Bỏ mục Giám sát của template vì dùng chung nhật ký với đề xuất 5.

## Tóm tắt

Tài liệu đề xuất trang "Quét sâu": đi hết mọi ổ đang bật và chỉ ra từng bản build, bộ cài, file trùng, file nén đã giải nén, file lớn bị bỏ quên và nhật ký cũ. Người dùng tự chọn từng mục. File được chuyển vào Thùng rác, bản build thì xoá hẳn vì tạo lại được.

**Độ ưu tiên**: Cao

**Tác động dự kiến**: trên máy khảo sát, riêng các bộ cài và bản phát hành cũ đã hơn 10 GB mà trang Dọn dẹp không nhìn thấy.

## 1. Vấn đề

### Hiện trạng

- **Chỉ xem chỗ đã biết**: trang Dọn dẹp đọc các thư mục cache có sẵn trong danh mục. Bộ cài, file trùng, file lớn không thuộc mục nào.
- **Bản build bị sót**: chỉ nhận `target` để yên 7 ngày và `node_modules` để yên 30 ngày, không vào thư mục bắt đầu bằng dấu chấm, không xuống quá 9 cấp.
- **Trang Xem ổ đĩa chỉ đo**: người dùng thấy thư mục to nhưng không biết thứ gì bên trong bỏ được.

### Ảnh hưởng

- 📉 **Ổ vẫn đầy** dù trang Dọn dẹp báo máy sạch.

### Yêu cầu

1. Phải đi hết mọi ổ đang bật, không giới hạn độ sâu.
2. Mỗi gợi ý phải có dấu hiệu nhận dạng kiểm tra được và nói rõ lý do.
3. File trùng phải giống nhau từng byte. Mỗi nhóm luôn còn ít nhất một bản.
4. Không chọn sẵn mục nào. Không bao giờ chạy theo lịch.
5. File của người dùng phải lấy lại được từ Thùng rác, trừ khi họ chọn xoá hẳn.
6. Không gợi ý thứ nằm trong phần mềm, game đang cài, công cụ và thư mục đồng bộ đám mây.
7. Quét phải huỷ được và vẫn hiện những gì đã tìm thấy.

## 2. Tổng quan giải pháp

| Nhóm | Dấu hiệu bắt buộc | Khi dọn |
|---|---|---|
| Bản build | Đúng tên thư mục **và** đúng file của dự án ở cạnh, xem bảng dưới | Xoá hẳn |
| Bộ cài, từ 5 MB | `.msi`, `.msix`, `.appx`, `.iso`, `.dmg`, `.pkg`, `.xip`; hoặc `.exe` có tên bộ cài hay dấu của Inno Setup, NSIS, WiX, InstallShield. Gộp cả các file `-1.bin` đi kèm | Thùng rác |
| Bản phát hành cũ | Nằm trong thư mục thành phẩm của dự án (`dist`, `release`…), cùng tên, chỉ khác số phiên bản, có bản mới hơn. Ngày tháng không phải số phiên bản | Thùng rác |
| File trùng | Cùng dung lượng, cùng SHA-256, không phải hardlink | Thùng rác |
| File nén đã giải nén | Mọi file trong `.zip` đều có mặt ngay cạnh đó, đúng dung lượng và CRC-32 | Thùng rác |
| File lớn để lâu | Từ 500 MB, không đổi trong 180 ngày | Thùng rác |
| Nhật ký, bản ghi lỗi, file tải dở | `.log`, `.dmp`, `.hprof` từ 10 MB hoặc `.crdownload`, `.part`; để yên 7 ngày. Không tính nhật ký giao dịch của cơ sở dữ liệu, và `.dmp` phải mang chữ ký của bản ghi lỗi | Thùng rác |

Bản build nhận được:

| Loại | Phần bị xoá | Dấu hiệu |
|---|---|---|
| Rust | `.fingerprint`, `build`, `deps`, `incremental` trong `target` | `CACHEDIR.TAG` và `.rustc_info.json`; profile có `.fingerprint` hoặc file khoá của Cargo |
| JavaScript | `node_modules` | `package.json` và file khoá, hoặc file khoá ở gốc workspace có ghi tên dự án con |
| Web | `.next`, `.nuxt`, `.svelte-kit`, `.parcel-cache`, `.angular`, `.turbo/cache` | `package.json` |
| .NET | `obj` | `*.csproj`, bên trong có `project.assets.json` hoặc `Debug`, `Release` |
| Maven | `classes`, `test-classes` trong `target` | `pom.xml` và `target/maven-status` |
| Gradle, Android | `.gradle`, và `intermediates`, `tmp`, `kotlin`, `classes` trong `build` | `build.gradle` |
| Python | `.venv`, `venv`, `.tox`, `.nox`, `.mypy_cache`, `.pytest_cache`, `.ruff_cache` | `pyvenv.cfg` và danh sách thư viện, hoặc `CACHEDIR.TAG` |
| C, C++ | `CMakeFiles`, `<tên>.dir`, `x64/Debug` của từng dự án, `.vs/**/ipch` | `CMakeCache.txt`, `*.vcxproj`; bên trong chỉ được có file trung gian đã biết |
| Swift | `.build` | `Package.swift` |
| Terraform | `.terraform/providers` | `.terraform.lock.hcl` |
| Unity, Unreal | `Library`, `Intermediate`, `DerivedDataCache` | `ProjectVersion.txt`, `*.uproject` |
| iOS, Flutter | `Pods`, `.dart_tool`, `build/<module>/intermediates` | `Podfile.lock`, `pubspec.yaml` |
| Electron | `win-unpacked` và tương tự | File cấu hình của electron-builder và gói đã đóng ở cạnh |
| PyInstaller | `build/<tên>` | `Analysis-00.toc` |

File chạy, bộ cài và gói đã build ra không thuộc nhóm này.

### Lợi ích chính

- ✅ **Thấy cả ổ**: mỗi thứ kèm lý do được gợi ý và lần cuối nó thay đổi.
- ✅ **Lỡ tay vẫn cứu được**: file vào Thùng rác.

## 3. Triển khai kỹ thuật

```mermaid
flowchart TD
    A[service.App] --> D[deep.Run]
    D --> W[Đi một lượt qua các ổ]
    W --> B[Bản build]
    W --> I[Bộ cài và bản cũ]
    W --> Z[So file zip với thư mục]
    W --> H[So nội dung file cùng cỡ]
    B & I & Z & H --> L[Danh sách mục]
    L --> S[StartSweep]
    S --> C[clean.Run]
    C --> G[guard.Check]
    C --> V[deep.Verify]
    C --> T[bin.Trash hoặc xoá hẳn]
```

`deep.Run` chỉ đọc. Việc xoá vẫn nằm ở `clean`, dùng chung khoá, sổ dọn dở, nhật ký và lịch sử với trang Dọn dẹp.

### API nội bộ

- `StartDeep()`: chạy nền, phát `deep:progress` rồi `deep:done` kèm danh sách mục.
- `CancelDeep()`: dừng, giữ lại những gì đã tìm thấy.
- `StartSweep(id, items, forever)`: dọn các mục đã chọn, phát `sweep:progress` và `sweep:done`.
- `CleanAll --deep`: in kết quả dạng JSON, không xoá gì.

## 4. Luồng dữ liệu

```mermaid
sequenceDiagram
    autonumber
    participant U as Người dùng
    participant A as service.App
    participant D as deep
    participant C as clean
    U->>A: Bấm Quét toàn bộ
    A->>D: Đi các ổ, so nội dung
    D-->>U: Tiến độ, rồi danh sách
    U->>A: Chọn mục, bấm Dọn
    A->>A: Kiểm mỗi nhóm trùng còn ít nhất một bản
    A->>C: Các mục đã chọn
    C->>D: Verify: nhận dạng lại, so lại từng byte với bản giữ
    C-->>U: Kết quả, phần nào đang ở Thùng rác
```

## 5. Bảo mật

- **Không vào**: Windows, Program Files, AppData, hồ sơ tài khoản khác, thư mục đồng bộ đám mây, thư viện Steam, `.git`, kho của công cụ (`.cargo`, `.vscode`…).
- **Phần mềm đang cài**: thư mục có `unins*.exe`, có file chạy kèm `.dll`, `Engine` hay `<tên>_Data`, thì cả cây bên trong không được gợi ý bộ cài, file trùng hay file lớn.
- **Gợi ý chọn nhanh**: chỉ gồm bản phát hành cũ, file nén đã giải nén, và bản trùng nằm ở Tải xuống hoặc mang tên bản sao ngay cạnh bản gốc. Bản trùng ở nơi khác có thể đang được một phần mềm dùng.
- **Mảnh của phần mềm**: `.dll`, `.pyd`, `.so`, `.jar` và tương tự không bao giờ bị coi là trùng.
- **Trong dự án**: không gợi ý file trùng và file nén, vì mã nguồn cần đủ file.
- **Thư mục có dấu chấm**: bản build chỉ được gợi ý khi nằm trong một git worktree, trừ `target` của Rust vốn tự nhận dạng được.
- **Hỏi lại ngay trước khi xoá**: `guard.Check`, giờ thay đổi, tiến trình đang chạy, `deep.Verify`, file đang mở.
- **Thùng rác quá nhỏ hoặc bị tắt**: báo trước trong hộp xác nhận, giữ file lại và nói lý do, không âm thầm xoá hẳn. Bộ cài nhiều file thì hỏi chỗ cho cả bộ trước.
- **Không gợi ý `node_modules` thiếu file khoá và môi trường Python thiếu danh sách thư viện**: không có gì để cài lại y hệt.
- **File chỉ có trên đám mây**: không đọc nội dung, để không làm máy tải về.

## 6. Cấu hình

Không thêm cài đặt. Dùng chung danh sách ổ đang tắt và thư mục luôn giữ lại.

## 7. Triển khai

Phát hành ở bản 1.1.

**Rollback**: file lấy lại từ Thùng rác. Bản build đã xoá thì build hoặc cài lại; file người dùng tự sửa bên trong các thư mục đó không khôi phục được.

## 8. Chất lượng mã

- ✅ **Testing**: từng dấu hiệu nhận dạng có ca đúng và ca giả; bản giữ bị sửa hoặc biến mất sau khi quét; chọn hết một nhóm trùng; zip thiếu một file; dừng giữa chừng.

## 9. Rủi ro và giảm thiểu

| Rủi ro | Ảnh hưởng | Khả năng | Giảm thiểu |
|---|---|---|---|
| Xoá bản trùng mà một ứng dụng đang cần đúng chỗ đó | Cao | Trung bình | Bỏ qua thư mục phần mềm và dự án, vào Thùng rác, không chọn sẵn |
| Bản sao lưu bị coi là thừa | Cao | Trung bình | Nút chọn nhanh bỏ qua nhóm có bản trong thư mục sao lưu |
| So nội dung lâu trên ổ cơ | Trung bình | Trung bình | So mẫu trước, một luồng cho ổ cơ, dừng được |
| APFS dùng chung dữ liệu giữa các bản sao nên lấy lại ít hơn số hiện | Thấp | Cao trên macOS | Nói rõ trong README |

## 10. Tham khảo

- [Cache Directory Tagging Specification](https://bford.info/cachedir/)
- [SHFILEOPSTRUCT](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/ns-shellapi-shfileopstructw)
- [trashItem(at:resultingItemURL:)](https://developer.apple.com/documentation/foundation/filemanager/trashitem(at:resultingitemurl:))
