# open-mdm làm gì

Hầu hết tổ chức lưu cùng một khách hàng hay nhà cung cấp ở nhiều hệ thống. Bộ
phận bán hàng viết tên một kiểu, kế toán viết kiểu khác, còn cửa hàng trực tuyến
lại có số điện thoại mới. Không ai biết chắc thật sự có bao nhiêu khách hàng, và
địa chỉ nào mới là địa chỉ đúng.

open-mdm gom bản ghi từ mọi hệ thống đó, tìm ra những bản ghi nói về cùng một
người hay một công ty, rồi giữ **một bản ghi đáng tin duy nhất** cho mỗi người,
mỗi công ty. Việc này gọi là quản lý dữ liệu chủ (master data management, viết
tắt là MDM).

## Một ví dụ

Ba hệ thống đang lưu các bản ghi sau:

| Hệ thống | Tên | Email | Điện thoại |
| --- | --- | --- | --- |
| CRM | Nguyễn Văn An | an.nguyen@example.com | 090 123 4567 |
| Cửa hàng trực tuyến | Nguyen Van An | AN.NGUYEN@example.com | +84 901 234 567 |
| ERP | Nguyễn Vân Anh | | 0901234567 |

Nếu so từng chữ cái thì đây là ba người khác nhau. open-mdm nhìn ra nhiều hơn:

- Hai bản ghi đầu có cùng tên, email và số điện thoại, chỉ khác cách viết. Hệ thống **tự gộp** chúng.
- Bản ghi thứ ba trùng số điện thoại và tên rất giống, nhưng không có email. An và Anh có thể là một người bị gõ sai tên, cũng có thể là hai người dùng chung số. Hệ thống **hỏi con người**.

Kết quả là một bản ghi chuẩn cho An, ghép từ những giá trị tốt nhất của hai hệ
thống, và một câu hỏi về Anh đang chờ người có thể quyết định.

## Các từ dùng trong tài liệu

| Từ | Nghĩa |
| --- | --- |
| Miền dữ liệu (domain) | Một loại đối tượng cần quản lý, ví dụ khách hàng hay nhà cung cấp |
| Nguồn (source) | Một hệ thống gửi bản ghi tới, ví dụ `crm` hay `erp` |
| Bản ghi nguồn (source record) | Một bản ghi đúng như nguồn đã gửi, được giữ nguyên |
| Bản ghi chuẩn (golden record) | Bản ghi đáng tin duy nhất của một người hay công ty, dựng từ mọi bản ghi nguồn của họ |
| Thuộc tính (attribute) | Một trường dữ liệu, ví dụ tên, email, điện thoại |
| So khớp (match) | So sánh hai bản ghi nguồn để quyết định chúng có phải là một hay không |
| Gộp (merge) | Đưa các bản ghi nguồn về chung một bản ghi chuẩn |
| Người duyệt (steward) | Người quyết định khi bằng chứng chưa rõ ràng |

## Bạn nhận được gì

- **Một câu trả lời duy nhất.** Hệ thống nào cũng có thể hỏi bản ghi chuẩn bằng mã riêng của mình, bằng email hay số điện thoại, và có kết quả sau vài mili giây.
- **Thay đổi ngay khi xảy ra.** Hệ thống khác đọc danh sách thay đổi, hoặc được gửi tới kèm chữ ký.
- **Lý do rõ ràng.** Mỗi giá trị chuẩn cho biết nó lấy từ nguồn nào. Mỗi thay đổi đều được ghi lại, kèm lý do và người thực hiện.
- **Đường lùi.** Gộp không làm mất bản ghi nguồn, nên gộp nhầm vẫn tách lại được.

## open-mdm không làm gì

- Không tự ghi ngược vào các hệ thống của bạn. open-mdm công bố bản ghi chuẩn; dùng nó thế nào là do từng hệ thống.
- Không phải CRM. Ở đây không có đơn hàng, phiếu hỗ trợ hay chiến dịch.
- Không đoán giá trị còn thiếu, không tra cứu người dùng ở nơi khác. open-mdm chỉ biết những gì các nguồn gửi tới.

## Đọc gì tiếp theo

| Bạn muốn | Hãy đọc |
| --- | --- |
| Hiểu hệ thống quyết định ra sao | [Nguyên lý hoạt động](how-it-works.md) |
| Nạp tệp, duyệt cặp nghi trùng, sửa giá trị | [Sử dụng ứng dụng web](using.md) |
| Hỏi Claude, ChatGPT hoặc Gemini về dữ liệu | [Trợ lý AI](assistants.md) |
| Đổi quy tắc hoặc thêm miền dữ liệu | [Thiết lập miền dữ liệu](configuring.md) |
| Kết nối một hệ thống khác | [Hướng dẫn tích hợp](integration.md) |
| Cài đặt và vận hành | [Hướng dẫn triển khai](deployment.md) |
