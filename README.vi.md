# open-mdm

Hệ thống quản lý dữ liệu chủ (MDM) nhanh, tự cài đặt được. open-mdm gom bản ghi từ
nhiều hệ thống nguồn, tìm ra những bản ghi nói về cùng một đối tượng, rồi giữ một
bản ghi chuẩn đáng tin cho mỗi đối tượng.

[English](README.md) · **Tiếng Việt**

Có sẵn hai miền dữ liệu là khách hàng và nhà cung cấp. Muốn thêm miền khác chỉ cần
một định nghĩa, viết ngay trong ứng dụng web. Ứng dụng có tiếng Anh và tiếng Việt.

## open-mdm làm được gì

- **Nạp:** qua HTTP theo lô hoặc tệp lớn, và nhập CSV trong ứng dụng web. Gửi lại một bản ghi không gây hại gì.
- **So khớp:** tự gộp khi bằng chứng mạnh; cặp còn nghi ngờ được đưa cho người duyệt kèm giải thích. Hiểu dấu tiếng Việt, số +84 và lỗi gõ.
- **Tin cậy:** bản ghi chuẩn được dựng từng trường, cho biết mỗi giá trị lấy từ nguồn nào. Giá trị không qua được kiểm tra thì báo lại chứ không dùng.
- **Sửa:** sửa giá trị, tách bản ghi gộp nhầm, ánh xạ mã về danh mục chuẩn. Việc so khớp không bao giờ đảo ngược quyết định của con người.
- **Đo:** gán nhãn một mẫu, xem quy tắc đúng đến đâu và nhận đề xuất tốt hơn.
- **Công bố:** tra cứu nhanh, luồng thay đổi có thứ tự và webhook có chữ ký.
- **Hỏi đáp:** mỗi người kết nối Claude, ChatGPT hoặc Gemini của mình qua Model Context Protocol. Trợ lý chỉ thấy những gì người đó được xem, giúp kết nối hệ thống khác nếu được phép, và tính năng này tắt cho tới khi quản trị viên bật.
- **Kiểm soát:** đăng nhập qua mọi dịch vụ OpenID Connect hoặc OAuth 2.0, ba vai trò, khoá riêng cho từng nguồn, nhật ký thao tác, xuất và xoá dữ liệu cá nhân.

## Tài liệu

Tài liệu này cũng nằm ngay trong ứng dụng web, đọc được mà không cần đăng nhập.

- [open-mdm làm gì](docs/vi/introduction.md)
- [Nguyên lý hoạt động](docs/vi/how-it-works.md)
- [Sử dụng ứng dụng web](docs/vi/using.md)
- [Trợ lý AI](docs/vi/assistants.md): kết nối Claude, ChatGPT và Gemini
- [Thiết lập miền dữ liệu](docs/vi/configuring.md)
- [Hướng dẫn tích hợp](docs/vi/integration.md)
- [Hướng dẫn triển khai](docs/vi/deployment.md)
- [Hiệu năng](docs/vi/performance.md)

## Chạy thử

```sh
docker compose up --build
```

Cách này chỉ để dùng thử: không cần đăng nhập, nên cổng chỉ mở cho chính máy của
bạn. Mở <http://localhost:8080>, rồi nạp hai bản ghi của cùng một người:

```sh
curl -X POST http://localhost:8080/api/v1/domains/customer/records \
  -H 'Content-Type: application/json' -d '{"records":[
    {"source":"crm","source_id":"1","attributes":{"name":"Nguyễn Văn An","email":"an@example.com","phone":"090 123 4567"}},
    {"source":"web","source_id":"9","attributes":{"name":"Nguyen Van An","email":"AN@example.com","phone":"+84901234567"}}]}'
```

Hướng dẫn cho lập trình viên nằm trong [README tiếng Anh](README.md#develop).

## Giấy phép

[Apache License 2.0](LICENSE).
