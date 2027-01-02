# Sử dụng ứng dụng web

Trang này đi theo menu của ứng dụng từ trên xuống dưới. Bạn thấy những gì là tuỳ vai trò,
do quản trị viên cấp sau lần đăng nhập đầu tiên.

| Vai trò | Được phép |
| --- | --- |
| Người xem | Đọc bản ghi, cặp nghi trùng, chất lượng và danh mục mã |
| Người duyệt | Thêm: nạp dữ liệu, quyết định cặp nghi trùng, tách, sửa giá trị, gán nhãn và sửa danh mục mã |
| Quản trị viên | Thêm: xoá, xuất, xoá sạch dữ liệu cá nhân, đổi mô hình và quy tắc, quản lý người dùng, khoá API và webhook |

Danh sách ở đầu menu dùng để chọn miền dữ liệu, ví dụ Khách hàng hay Nhà cung cấp;
các trang nằm ngay dưới nó thuộc về miền đang chọn. Chọn ngôn ngữ ở cuối menu. Trên
điện thoại, nút ở góc trên bên phải dùng để mở menu.

## Thử với tệp của bạn

1. Xuất vài trăm khách hàng từ một hệ thống ra tệp CSV. Nạp tệp ở trang **Nhập** và đặt tên nguồn là `crm`.
2. Làm tương tự với hệ thống thứ hai, đặt tên là `web`.
3. Mở trang **Nghi trùng** và quyết định khoảng mười cặp. Xem vì sao từng cặp có mặt ở đó.
4. Mở trang **Bản ghi**, tìm một người bạn biết rồi mở bản ghi ra. Xem từng giá trị lấy từ đâu.

Đến đây bạn đã đi qua mọi việc của người duyệt. Nếu các câu hỏi ở trang Nghi trùng
phần lớn quá hiển nhiên, hoặc có lần gộp sai, hãy chỉnh
[quy tắc](configuring.md) trước khi nạp toàn bộ dữ liệu.

## Nạp một tệp

Trang **Nhập** nhận tệp CSV có dòng tiêu đề, tối đa 200 MB. Dấu phẩy, chấm phẩy
hay tab đều được. Tệp từ Excel cũng dùng được; nếu chữ có dấu bị lỗi, hãy lưu tệp
dạng "CSV UTF-8".

1. Chọn tệp.
2. Đặt tên **hệ thống nguồn**. Cùng một hệ thống thì luôn dùng cùng một tên: tên này đi với mã để open-mdm biết bản ghi nào đã có.
3. Chọn **cột chứa mã riêng của nguồn**. Mã phải giữ nguyên qua mọi lần xuất. Số thứ tự dòng thì không dùng được.
4. Ghép các cột với thuộc tính. Cột có tên quen thuộc được điền sẵn.
5. Xem các dòng đầu rồi bấm **Nhập**.

Bạn sẽ được đưa tới trang **Tác vụ**, nơi có thanh tiến độ. Lúc này đóng trình
duyệt cũng được.

Dòng không lưu được, ví dụ thiếu tên, sẽ bị từ chối; các dòng khác vẫn được nạp.
Tải các dòng bị từ chối ở trang Tác vụ. Trong tệp có một cột ghi rõ từng dòng sai
ở đâu. Sửa xong thì nạp lại, chọn `source_id` làm cột mã. Các dòng bị từ chối tự
xoá sau 7 ngày.

Mỗi lần nạp thay toàn bộ giá trị cũ của chính các bản ghi đó. Cột nào bạn bỏ qua
thì thuộc tính tương ứng của nguồn này sẽ trống.

## Tìm một bản ghi

Trang **Bản ghi** tìm trong mọi giá trị chuẩn, không phân biệt chữ hoa, dấu hay
thứ tự từ: gõ `nguyen an` vẫn ra Nguyễn Văn An. Với số điện thoại, hãy gõ các chữ
số đúng như cách viết trong bản ghi.

Mở bản ghi để xem dữ liệu đến từ đâu:

![Một bản ghi chuẩn. Mỗi hàng là một thuộc tính, giá trị chuẩn đứng trước, giá trị của từng nguồn ở bên cạnh. Giá trị đang dùng được tô nền.](../images/record.vi.png)

- Cột thứ hai là bản ghi chuẩn. Các cột sau là những bản ghi nguồn tạo nên nó.
- Giá trị được tô nền là giá trị đang dùng.
- Dòng "Không dùng" dưới một giá trị cho biết nó không qua được kiểm tra nào.
- **Lịch sử** liệt kê mọi phiên bản, kèm lý do và người thực hiện.

## Quyết định các cặp nghi trùng

Trang **Nghi trùng** gồm những cặp quá giống để bỏ qua nhưng chưa đủ chắc để tự
gộp.

![Hai bản ghi nguồn đặt cạnh nhau. Với mỗi thuộc tính, bảng cho biết hai giá trị giống nhau bao nhiêu và góp bao nhiêu vào điểm.](../images/review.vi.png)

- **Độ giống** cho biết hai giá trị giống nhau đến mức nào.
- **Góp vào điểm** cho biết thuộc tính đó đóng góp bao nhiêu. Cộng lại sẽ ra con số ở góc trên bên trái.
- **Không so sánh** nghĩa là một bên không có giá trị dùng được, hoặc thuộc tính này không có quy tắc.

Sau đó chọn:

- **Là một, gộp lại** đưa cả hai về chung một bản ghi chuẩn, cùng với mọi bản ghi đã gộp với chúng từ trước.
- **Khác nhau, để riêng** được ghi nhớ. Cặp này sẽ không hiện lại.

Nếu chưa biết, cứ để cặp đó ở nguyên. Chờ thêm không ảnh hưởng gì. Hỏi khách hàng
hoặc xem lại ở hệ thống nguồn vẫn tốt hơn là đoán.

Vài gợi ý:

| Bạn thấy | Thường là |
| --- | --- |
| Cùng số điện thoại, khác tên | Người một nhà, hoặc số của công ty |
| Cùng email, tên gần giống | Cùng một người, bị gõ sai |
| Cùng tên và số điện thoại, không có email | Nhiều khả năng là một người; hãy so địa chỉ |

## Sửa một giá trị

Bấm **Sửa** cạnh giá trị chuẩn, gõ giá trị đúng rồi lưu. Từ đó giá trị của bạn
được dùng, dù các nguồn gửi gì đi nữa. Bấm **Dùng lại giá trị từ nguồn** để bỏ
phần đã sửa.

Việc sửa chỉ đổi bản ghi chuẩn. Nếu giá trị sai ở hệ thống nguồn, hãy nhờ sửa cả ở
đó.

## Hoàn tác một lần gộp sai

Mở bản ghi chuẩn và bấm **Tách ra** dưới bản ghi nguồn không thuộc về nó. Bản ghi
đó có bản ghi chuẩn riêng, và hai bên sẽ không bị gộp lại.

Tách cũng là một dấu hiệu: nếu phải tách thường xuyên thì
[quy tắc](configuring.md) đang gộp quá dễ dãi.

## Theo dõi việc chạy lâu

Trang **Tác vụ** hiện các lần nạp, và việc so khớp lại sau khi đổi quy tắc. Tác vụ
bị ngắt giữa chừng, ví dụ do khởi động lại, sẽ chạy tiếp từ chỗ dừng.

## Hỏi trợ lý AI

Ở trang **Trợ lý AI**, bạn kết nối Claude, ChatGPT hoặc Gemini của mình, nếu quản trị
viên đã bật tính năng này. Sau đó bạn có thể hỏi về các bản ghi bằng lời của mình. Trang
này liệt kê các kết nối của bạn và cho phép ngắt chúng. Từng bước có ở trang
[Trợ lý AI](assistants.md).

## Quản trị

Trang **Quản trị** có năm phần:

- **Người dùng:** tất cả những ai đã đăng nhập. Cấp vai trò cho họ, hoặc thu lại bằng "Không có quyền"; thay đổi có hiệu lực ngay.
- **Khoá API:** mỗi hệ thống kết nối dùng một khoá. Khoá có ghi nguồn chỉ được nạp bản ghi của nguồn đó; khoá không ghi nguồn chỉ được đọc. Khoá chỉ hiện một lần.
- **Webhook:** các địa chỉ nhận mọi thay đổi. Xem [hướng dẫn tích hợp](integration.md#webhook).
- **Trợ lý AI:** những trợ lý được phép kết nối, và trợ lý có được thay đổi và thiết lập tích hợp hay không. Ban đầu mục này tắt. Xem [Bật tính năng](assistants.md#bật-tính-năng).
- **Nhật ký thao tác:** ai làm gì, lúc nào. Nhật ký không bao giờ chứa giá trị của bản ghi.

Trong mỗi bản ghi chuẩn, quản trị viên còn thấy:

- **Xoá**, dành cho từng bản ghi nguồn.
- **Xuất toàn bộ dữ liệu đang giữ**, để trả lời khi một người hỏi bạn đang lưu gì về họ.
- **Xoá sạch bản ghi này**, để xoá một người cùng mọi nguồn và lịch sử. Thao tác này không khôi phục được. Hãy xoá người đó ở cả các hệ thống nguồn, nếu không lần nạp sau họ sẽ xuất hiện lại.

## Khi có gì đó không như mong đợi

**Hai bản ghi đáng lẽ phải gộp mà không gộp.** Trước hết hãy xem trang Nghi trùng.
Nếu không có cặp đó, nguyên nhân là một trong các điều sau:

- Hai bên không chung email hay số điện thoại nào, nên chưa từng được so sánh.
- Một giá trị không qua được kiểm tra. Mở cả hai bản ghi và tìm dòng "Không dùng".
- Trước đó đã có người để riêng hoặc tách chúng.
- Giá trị chung xuất hiện ở hơn 100 bản ghi nên không còn được tính.

**Hai bản ghi bị gộp nhầm.** Hãy tách chúng, rồi xem chúng trùng nhau ở giá trị
nào. Những giá trị như email `info@` hay số tổng đài thì nên bỏ khỏi nguồn, hoặc
giảm trọng số của thuộc tính đó.

**Giá trị chuẩn không như tôi nghĩ.** Quy tắc của thuộc tính chọn giữa giá trị mới
nhất và nguồn đáng tin nhất. Nếu nguồn không gửi thời điểm thay đổi, thời điểm nạp
được dùng để xét mới cũ.

**Người đã xoá sạch lại xuất hiện.** Vẫn còn một nguồn lưu người đó và đã gửi lại.
