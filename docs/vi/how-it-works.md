# Nguyên lý hoạt động

Mọi bản ghi đều đi qua cùng các bước, dù đến từ một tệp hay từ hệ thống khác.

![Các nguồn gửi bản ghi tới. open-mdm làm sạch giá trị, tìm ứng viên và chấm điểm từng cặp. Bằng chứng mạnh thì gộp, cặp còn nghi ngờ thì hỏi con người, còn lại để riêng. Bản ghi chuẩn được công bố cho các hệ thống khác.](../images/flow.vi.svg)

Các con số dưới đây là của miền khách hàng có sẵn. Bạn đổi được tất cả; xem
[Thiết lập miền dữ liệu](configuring.md).

## 1. Giữ nguyên bản ghi nhận được

Bản ghi nguồn được lưu theo tên nguồn và mã của nó ở nguồn đó, ví dụ `crm` và
`1001`. Gửi lại y hệt thì không có gì thay đổi. Gửi bản mới hơn thì bản cũ được
thay thế. Giá trị gốc luôn xem lại được.

## 2. Làm sạch giá trị

Mỗi giá trị đều được kiểm tra. Giá trị không đạt, ví dụ email thiếu tên miền, vẫn
hiện trên bản ghi nguồn kèm lý do, nhưng không được dùng.

Để so sánh, các giá trị được đưa về cùng một dạng:

| Loại | Giá trị gốc | Dạng để so sánh |
| --- | --- | --- |
| Tên | `Nguyễn Văn ĐỨC` | `nguyen van duc` |
| Email | `An@Example.COM` | `an@example.com` |
| Điện thoại | `090 123 4567`, `+84 90 123 4567`, `0084901234567` | `84901234567` |
| Mã | `VN-01` | `vn01` |

Dạng này chỉ dùng để so sánh và tìm kiếm. Bản ghi chuẩn vẫn hiện giá trị đúng như
nguồn đã viết.

## 3. Tìm ứng viên

So mỗi bản ghi với mọi bản ghi khác thì không bao giờ xong: một triệu bản ghi tạo
ra 500 tỷ cặp. Vì vậy open-mdm chỉ so những bản ghi có chung một **khoá**. Với
khách hàng, khoá là email và số điện thoại.

Nếu khoá bị gõ sai thì cặp trùng sẽ bị bỏ lỡ. Vì thế miền khách hàng có thêm cách
thứ hai: hai bản ghi cũng được so nếu tên có cùng các chữ cái đầu, và một nửa của
email hoặc số điện thoại giống nhau.

Giá trị xuất hiện ở hơn 100 bản ghi, ví dụ `none@example.com`, sẽ không còn được
dùng làm khoá, vì nó không cho biết ai là ai.

## 4. Chấm điểm từng cặp

Với mỗi thuộc tính mà **cả hai** bản ghi đều có, open-mdm đo độ giống nhau, từ 0
đến 100%:

| Thuộc tính | Cách so sánh | Trọng số |
| --- | --- | --- |
| Tên | Văn bản gần giống: càng nhiều chữ cái trùng đúng thứ tự thì càng cao | 0,40 |
| Email | 100% nếu giống hệt, 80% nếu sai một ký tự, còn lại là 0 | 0,35 |
| Điện thoại | Giống như email | 0,25 |

Điểm là trung bình của các độ giống này, mỗi thuộc tính tính theo trọng số của
nó. Tổng trọng số của những thuộc tính so sánh được cho biết có **bao nhiêu bằng
chứng**. Cả hai con số đều quan trọng:

| Quyết định | Điểm tối thiểu | Bằng chứng tối thiểu |
| --- | --- | --- |
| Tự gộp | 0,92 | 0,70 |
| Hỏi con người | 0,65 | 0,50 |
| Để riêng | mọi trường hợp còn lại | |

Bốn cặp sau cho thấy cách tính:

| Cặp | Tên | Email | Điện thoại | Điểm | Bằng chứng | Quyết định |
| --- | --- | --- | --- | --- | --- | --- |
| Nguyễn Văn An và Nguyen Van An, cùng email và số điện thoại | 100% | 100% | 100% | 1,00 | 1,00 | Tự gộp |
| Trần Thị Bình và Tran Thi Bnih, cùng email, số điện thoại lệch một chữ số | 98% | 100% | 80% | 0,94 | 1,00 | Tự gộp |
| Nguyễn Văn An và Nguyễn Vân Anh, cùng số điện thoại, một bên không có email | 99% | – | 100% | 0,99 | 0,65 | Hỏi |
| Trần Thị Bình và Lê Hoàng Nam, cùng số điện thoại, một bên không có email | 54% | – | 100% | 0,72 | 0,65 | Hỏi |

Cặp thứ ba đáng để ý. Điểm gần như tuyệt đối mà vẫn không tự gộp, vì chỉ tên và số
điện thoại thì chưa đủ bằng chứng: người trong một nhà hay dùng chung số. Còn nếu
chỉ trùng tên thì hệ thống thậm chí không hỏi, vì ở Việt Nam rất nhiều người
trùng tên nhau.

Ngoài ra còn có [phương pháp thống kê](configuring.md#phương-pháp-thống-kê), tự
học trọng số từ dữ liệu của bạn.

## 5. Gộp, hỏi hoặc để riêng

- **Gộp:** các bản ghi nguồn về chung một bản ghi chuẩn. Bản ghi chuẩn có trước giữ nguyên mã, nên mã mà hệ thống khác đang lưu vẫn dùng được.
- **Hỏi:** cặp này nằm ở trang Nghi trùng cho tới khi có người duyệt quyết định.
- **Để riêng:** không có gì xảy ra. Một bản ghi đến sau vẫn có thể nối hai bên lại.

## 6. Dựng bản ghi chuẩn

Bản ghi chuẩn được ghép từng thuộc tính một, không chép nguyên từ một nguồn:

1. Nếu người duyệt đã sửa giá trị thì dùng giá trị đã sửa.
2. Nếu chưa, quy tắc của thuộc tính quyết định: lấy từ **nguồn đáng tin nhất**, hoặc lấy giá trị **mới nhất**.
3. Giá trị trống hoặc không qua được kiểm tra thì không bao giờ được chọn.

Giả sử mức tin cậy giảm dần theo thứ tự `crm`, `erp`, `web`. Bản ghi của An trong
[ví dụ](introduction.md#một-ví-dụ) trở thành:

| Thuộc tính | CRM, tháng 11 | Cửa hàng trực tuyến, tháng 12 | Quy tắc | Bản ghi chuẩn |
| --- | --- | --- | --- | --- |
| Tên | Nguyễn Văn An | Nguyen Van An | Mới nhất | Nguyen Van An |
| Email | an.nguyen@example.com | AN.NGUYEN@example.com | Đáng tin nhất | an.nguyen@example.com |
| Điện thoại | 090 123 4567 | +84 901 234 567 | Đáng tin nhất | 090 123 4567 |
| Địa chỉ | 12 Lê Lợi, Quận 1 | 45 Trần Hưng Đạo, Quận 5 | Mới nhất | 45 Trần Hưng Đạo, Quận 5 |

Địa chỉ mới nhất nhiều khả năng là đúng. Tên mới nhất cũng đúng nhưng mất dấu.
Nếu không muốn vậy, hãy vào trang Mô hình để tên lấy theo nguồn đáng tin nhất,
hoặc sửa riêng giá trị này.

## 7. Công bố thay đổi

Mỗi thay đổi của bản ghi chuẩn có một phiên bản, một lý do và một dòng trong lịch
sử. Hệ thống khác nhận thay đổi qua [tra cứu, luồng thay đổi hoặc
webhook](integration.md).

## Ba cam kết

**Con người luôn thắng.** Những gì người duyệt đã gộp, để riêng, tách hay sửa đều
được ghi nhớ. Việc so khớp không bao giờ đảo ngược chúng, kể cả khi quy tắc thay
đổi. Nếu một bản ghi mới sắp nối hai bản ghi đã được để riêng, open-mdm sẽ hỏi lại
chứ không tự làm.

**Gộp không làm mất gì.** Bản ghi nguồn luôn còn nguyên, nên lần gộp nào cũng tách
lại được. Chỉ quản trị viên mới xoá được dữ liệu.

**Thứ tự gửi không quan trọng.** Bản ghi có thể đến hai lần, đến trễ hoặc lộn xộn.
Bản cũ không bao giờ đè lên bản mới, miễn là nguồn gửi kèm thời điểm thay đổi.
