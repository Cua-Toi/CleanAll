# CleanAll

[English](README.md)

CleanAll tìm những file mà máy tự tạo lại được, như cache, file tạm cũ và bản build cũ, trên mọi ổ cứng của máy. Ứng dụng cho bạn biết từng thứ là gì và chỉ xoá những gì bạn chọn. Chạy trên Windows 10/11 và macOS 12 trở lên.

![CleanAll liệt kê mục an toàn và mục cần cân nhắc trên ba ổ](docs/images/clean-vi.png)

- **Quét mọi ổ cứng.** Tắt được từng ổ trong Cài đặt. Ổ mạng và ổ đám mây không bao giờ bị quét.
- **Chia theo ngày, tuần, tháng**, để thứ nào dọn quá dày làm ứng dụng chậm thì được dọn thưa hơn.
- **Lịch tự động** nếu bạn muốn, dùng Task Scheduler hoặc launchd. CleanAll không để gì chạy ngầm.
- **Quét sâu** cả ổ đĩa để tìm bản build, bộ cài, bản phát hành cũ, file trùng, file nén đã giải nén và file lớn để lâu. Bạn tự chọn từng mục.
- **Nhật ký từng file đã xoá**, có đường dẫn và dung lượng.
- **Trang Xem ổ đĩa** cho biết thư mục và file nào lớn nhất. Trang này chỉ đo.
- **Không kết nối mạng.** Không thu thập dữ liệu, không quảng cáo, không tài khoản. Xem [PRIVACY.vi.md](PRIVACY.vi.md).

Gặp lỗi, hoặc thấy thứ gì nên hay không nên dọn? [Báo ở mục Issues](../../issues).

## Trước khi dọn

Trang Dọn dẹp xoá hẳn chứ không chuyển vào Thùng rác, vì để trong đó thì ổ đĩa vẫn đầy. Trang Quét sâu thì khác, [xem bên dưới](#quét-sâu).

Mỗi mục thuộc một trong hai loại: an toàn, hoặc "Cân nhắc trước khi xoá". Mục an toàn sẽ được tạo lại hoặc tải lại khi cần. Mục cần cân nhắc không bao giờ được chọn sẵn và không bao giờ bị lịch tự động xoá:

| Mục cần cân nhắc | Bạn mất gì |
|---|---|
| Thùng rác quá 30 ngày | Chính những file đó |
| Thư mục Temp bạn đã dời ra ngoài hồ sơ người dùng (Windows) | Những gì bạn tự cất trong đó |
| Phiên bản cũ của ứng dụng | Muốn quay về bản cũ thì phải tải lại |
| Bản build Rust cũ, `node_modules` không đổi trong 30 ngày | Thời gian build hoặc cài lại, và chỗ bạn tự sửa trong `node_modules` |
| Bản ghi lỗi màn hình xanh (Windows, cần quyền quản trị) | Dữ liệu để tìm nguyên nhân lần lỗi đó |
| File hỗ trợ thiết bị cũ của Xcode | File gỡ lỗi của bản hệ điều hành mà thiết bị không còn dùng |

CleanAll tìm `node_modules` và bản build Rust cũ trên mọi ổ, kể cả dự án để trong Tài liệu, Desktop hay Tải xuống, nhưng không tìm trong thư mục đồng bộ đám mây như OneDrive hay Dropbox. Đó là các mục cần cân nhắc. Ngoài hai thứ này, trang Dọn dẹp và lịch tự động không bao giờ đụng tới tài liệu, ảnh, thư mục Tải xuống, mật khẩu, cookie, lịch sử duyệt web, tin nhắn, cũng như registry, WinSxS, Prefetch của Windows và cache của Apple. Ứng dụng nào đang mở thì cache của nó được bỏ qua.

## Quét sâu

Quét sâu tìm cả những thứ nằm ngoài các vị trí cache đã biết. Trang này không bao giờ chọn sẵn mục nào và không chạy theo lịch. Mỗi kết quả đều nói rõ vì sao nó có trong danh sách:

| Nhóm | CleanAll nhận ra nhờ | Khi dọn |
|---|---|---|
| Bản build và thư viện | Tên thư mục và file của dự án nằm cạnh nó: Rust, JavaScript, các bộ khung web, .NET, Gradle, Python, CMake, Unity, Unreal, iOS, Flutter, Electron, PyInstaller | Xoá hẳn |
| Docker và máy ảo điện thoại | Container, image, volume, build cache, máy ảo và runtime iOS, máy ảo và ảnh hệ điều hành Android không dùng quá 10 ngày. Thêm `CoreSimulator.log` từ 10 MB, không xét ngày | Xoá hẳn |
| Bộ cài | `.msi`, `.msix`, `.appx`, `.iso`, `.dmg`, `.pkg`, `.xip`, hoặc `.exe` do công cụ làm bộ cài tạo ra, từ 5 MB | Thùng rác |
| Bản phát hành cũ | Cùng thư mục, cùng tên, số phiên bản thấp hơn | Thùng rác |
| File trùng | Cùng dung lượng và SHA-256, được so lại từng byte ngay trước khi dọn. Luôn còn lại một bản | Thùng rác |
| File nén đã giải nén | Mọi file trong `.zip` đều đã có ngay cạnh nó, đúng dung lượng | Thùng rác |
| Bản sao lưu | File và thư mục có tên nói vậy (`backup`, `sao lưu`, `.bak`, `.old`, `tên.bak-20260101`), đuôi của phần mềm sao lưu, mọi thứ nằm ngay trong một thư mục sao lưu, và bản sao lưu iPhone, iPad. Từ 5 MB, không xét ngày, kể cả trong thư mục ẩn. Có bản mới hơn nằm cạnh thì được chỉ ra | Thùng rác |
| File lớn để lâu | Từ 500 MB, không đổi trong 180 ngày | Thùng rác |
| Nhật ký, bản ghi lỗi, file tải dở | Để yên 7 ngày | Thùng rác |

Bạn có thể chọn xoá hẳn thay cho Thùng rác. File nào Thùng rác không chứa nổi thì CleanAll để nguyên và báo cho bạn.

Với Docker, CleanAll hỏi Docker đang chạy trên chính máy này. Ứng dụng không tự mở Docker, không nối tới Docker ở máy khác và không bao giờ ép xoá. Với máy ảo iOS, ứng dụng hỏi `simctl` của Xcode. Ngay trước khi xoá, từng mục được hỏi lại; mục nào vừa được dùng thì giữ nguyên. Chọn image hay volume mà một container đã dừng còn cần thì container đó cũng được chọn theo.

Bản sao lưu có thể là bản duy nhất còn giữ dữ liệu của bạn, nên CleanAll không bao giờ gợi ý xoá. Chọn cả một thư mục sao lưu thì những mục riêng nằm bên trong nó thôi được chọn, và ngược lại. Thư mục nào đã đổi từ lúc quét, hoặc có file đang mở, thì được giữ nguyên. Bản sao lưu do Windows hay Time Machine quản lý không được liệt kê.

Ngoài những thứ đó, Quét sâu không vào thư mục hệ thống, Program Files, AppData hay Library, phần mềm và game đã cài, thư mục đồng bộ đám mây, và kho của công cụ lập trình như `.cargo`, `.vscode`. File chỉ có trên đám mây không bao giờ bị tải về. Bên trong một dự án, file trùng và file nén không được liệt kê, vì dự án có thể cần đủ mọi bản.

## Cài đặt

Tải file `.exe` cho Windows hoặc `.dmg` cho macOS, kèm `SHA256SUMS.txt`, ở [bản phát hành mới nhất](../../releases/latest). Tính mã băm rồi so với dòng của file đó trong `SHA256SUMS.txt` (không phân biệt chữ hoa, chữ thường):

```
Get-FileHash CleanAll-*-windows-x64.exe  # PowerShell trên Windows
shasum -a 256 -c SHA256SUMS.txt --ignore-missing   # Terminal trên macOS, trong thư mục vừa tải
```

**Windows.** Chạy file đó, không cần cài. Nếu dùng lịch tự động thì hãy để file ở một chỗ cố định. File chưa có chữ ký số nên SmartScreen có thể cảnh báo: chỉ khi mã băm khớp mới chọn **More info** rồi **Run anyway**. Windows 10 có thể cần thêm [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/).

**macOS.** Ứng dụng chưa được Apple công chứng nên lần đầu sẽ bị chặn. Chỉ làm tiếp khi mã băm khớp:

1. Mở file `.dmg` rồi kéo CleanAll vào Applications (Ứng dụng).
2. Mở CleanAll một lần rồi đóng cảnh báo.
3. Vào **Cài đặt hệ thống > Quyền riêng tư & Bảo mật** (System Settings > Privacy & Security), cuộn xuống và bấm **Vẫn mở** (Open Anyway). Trên macOS 12 là **Tùy chọn hệ thống > Bảo mật & quyền riêng tư > Cài đặt chung**.
4. Xác nhận là CleanAll mở. Từ lần sau macOS không hỏi nữa.

Muốn quét cả Thùng rác, ổ ngoài và dự án trong Documents, Desktop, Downloads thì bật CleanAll trong **Quyền truy cập đầy đủ vào ổ đĩa** (Full Disk Access). Không bật thì phần còn lại vẫn dùng được.

Muốn biết chắc file được dựng từ kho mã này: chạy `gh attestation verify` với file đó, kèm `--repo` là tên kho này.

## Gỡ bỏ

Tắt hết các lịch trong CleanAll trước, rồi xoá ứng dụng. Cài đặt và nhật ký nằm ở `%LOCALAPPDATA%\CleanAll` trên Windows và `~/Library/Application Support/CleanAll` trên macOS; không cần nữa thì xoá luôn thư mục đó. Trên Windows, phần thông báo còn ghi tên ứng dụng ở `HKCU\Software\Classes`, trong các khoá có chữ CleanAll.

## Giới hạn đã biết

- Trên Windows, ổ exFAT và FAT vẫn được quét, nhưng Windows không xác nhận được file ở đó có đang dùng hay không, nên CleanAll giữ lại.
- Trên macOS, Thùng rác của ổ exFAT và FAT bị bỏ qua, vì các ổ này không ghi lại lúc file được chuyển vào đó.
- Trên macOS, ứng dụng mở từ Dock không thấy biến môi trường đặt trong `.zshrc`, nên cache bạn dời theo cách đó sẽ không được tìm thấy.
- Trên macOS, các bản sao tạo bằng Finder trên ổ APFS dùng chung dữ liệu cho tới khi một bản thay đổi, nên xoá file trùng có thể lấy lại được ít hơn con số hiện ra.
- CleanAll không thấy chương trình chạy trong WSL, máy ảo hay container. Nếu chúng dùng `node_modules` của một dự án, hãy thêm dự án đó vào danh sách luôn giữ lại.
- Quét sâu không liệt kê `node_modules` thiếu file khoá, dự án con trong workspace của Yarn 1, và môi trường Python thiếu danh sách thư viện: không có gì cho biết phải cài lại những gì.
- Docker không ghi lại những lần chạy image bằng `--rm`, nên image bạn dùng kiểu đó hằng ngày vẫn có thể nằm trong danh sách.
- Docker không ghi lại lần cuối một volume được dùng. Volume không còn container nào, chẳng hạn sau `docker compose down`, thì ngày hiện ra là ngày tạo.
- Trên Windows, ổ ảo của Docker không tự nhỏ lại. Docker dùng lại chỗ vừa trống, nhưng ổ đĩa chưa trống ra ngay.
- Docker phải đang chạy thì mới quét được. Docker cài trong một bản WSL mà không có Docker Desktop thì không được thấy.
- Danh sách luôn giữ lại lưu theo đường dẫn. Ổ rời đổi chữ cái thì phải thêm lại thư mục.

## Dòng lệnh

```
CleanAll --scan                         in kết quả quét dạng JSON, không xoá gì
CleanAll --deep                         in kết quả quét sâu dạng JSON, không xoá gì
CleanAll --auto daily|weekly|monthly    chạy một lịch đang bật
CleanAll --version
```

## Tự dựng

Cần Go 1.26 và Node 24, thêm `windres` (MinGW-w64) trên Windows hoặc Xcode Command Line Tools trên macOS.

```
.\build.ps1        # Windows: bin\CleanAll.exe
./build-mac.sh     # macOS:   bin/CleanAll.app, .zip và .dmg
```

Muốn thử mà không sợ mất gì, `scripts/sandbox.ps1` và `scripts/sandbox-mac.sh` dựng một hồ sơ người dùng giả để dọn. Xem [CONTRIBUTING.md](CONTRIBUTING.md). Thiết kế từng tính năng ở [docs/proposals](docs/proposals/README.md).

## Giấy phép

[MIT](LICENSE). Phông Be Vietnam Pro dùng SIL Open Font License; xem [THIRD_PARTY.md](THIRD_PARTY.md).
