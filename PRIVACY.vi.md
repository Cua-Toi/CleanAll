# Quyền riêng tư

[English](PRIVACY.md)

CleanAll không thu thập, không gửi và không bán dữ liệu nào. Ứng dụng không kết nối mạng: không đo lường, không gửi báo cáo lỗi, không tự kiểm tra bản mới, không có tài khoản.

**Đọc những gì.** Tên, dung lượng và ngày của file trên các ổ bạn để bật; vài file cho biết một thư mục là dự án (như `package.json`); nội dung những file mà Quét sâu phải so hay kiểm tra (file có thể trùng nhau, bộ cài, file `.zip`); tên máy ghi trong `Info.plist` của bản sao lưu iPhone, iPad; và danh sách chương trình đang chạy, để bỏ qua ứng dụng đang mở. Với các công cụ như Node.js và Python, ứng dụng đọc thêm dòng lệnh và thư mục làm việc để biết dự án nào đang chạy. Nếu máy có Docker hay Xcode, ứng dụng hỏi thêm chúng đang giữ những gì, qua socket của Docker trên chính máy này và `simctl` của Xcode. Ứng dụng không bao giờ nối tới Docker ở máy khác. Những thông tin này không được lưu lại.

**Lưu những gì, và chỉ trên máy của bạn.** Cài đặt, lịch sử các lượt dọn, và nhật ký ghi đường dẫn cùng dung lượng từng file đã xoá hay đã chuyển vào Thùng rác, cùng tên từng mục của Docker và máy ảo đã xoá. Tất cả nằm ở `%LOCALAPPDATA%\CleanAll` trên Windows và `~/Library/Application Support/CleanAll` trên macOS. Xoá thư mục đó là hết các dữ liệu này. Hãy tắt hết lịch trước; phần [Gỡ bỏ](README.vi.md#gỡ-bỏ) nói rõ hệ thống còn giữ gì. Nhật ký có tên file, nên hãy xem lại trước khi gửi kèm báo lỗi.

**Mở những gì.** Nút mở trang tải bản mới trong Cài đặt chỉ mở trình duyệt khi bạn bấm vào. Từ đó áp dụng chính sách của trang web ấy. Bản bạn tự dựng không có nút này, trừ khi bạn tự đặt địa chỉ.

Giao diện do Microsoft Edge WebView2 vẽ trên Windows và WebKit vẽ trên macOS. Đó là thành phần của hệ thống, theo chính sách của Microsoft và Apple. CleanAll chỉ nạp vào đó các file có sẵn trong ứng dụng.
