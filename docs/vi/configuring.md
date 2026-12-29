# Thiết lập miền dữ liệu

Mỗi miền dữ liệu được mô tả bằng một **mô hình**: gồm các thuộc tính, cách so sánh
chúng và khi nào thì gộp. Khách hàng và Nhà cung cấp có sẵn. Quản trị viên sửa
chúng, hoặc thêm miền mới, ở trang **Mô hình** mà không cần lập trình.

## Trước khi bắt đầu

Hãy trả lời bốn câu hỏi sau, tốt nhất là cùng những người hiểu dữ liệu:

1. **Những hệ thống nào gửi bản ghi**, và bạn tin hệ thống nào nhất?
2. **Thuộc tính nào nhận diện được** một đối tượng? Với công ty là mã số thuế, với người là email hay số điện thoại.
3. **Thuộc tính nào chỉ để tham khảo**, ví dụ địa chỉ?
4. **Gộp nhầm hay bỏ sót thì tệ hơn?** Với đa số là gộp nhầm. Khi đó hãy giữ ngưỡng cao và để con người quyết định nhiều hơn.

## Thuộc tính

| Thiết lập | Ý nghĩa |
| --- | --- |
| Nhãn, Nhãn tiếng Việt | Chữ hiện cho người dùng. Nếu không có nhãn tiếng Việt, nhãn kia được dùng cho cả hai ngôn ngữ |
| Tên trong API | Tên mà hệ thống khác gửi tới. Chỉ gồm chữ thường, chữ số và `_` |
| Loại | Cách đưa giá trị về một dạng để so sánh: văn bản, tên, email, điện thoại hay mã |
| Khi các nguồn khác nhau | Dùng giá trị mới nhất hay giá trị của nguồn đáng tin nhất |
| Cách so sánh | Giống hệt, cho phép sai một ký tự, văn bản gần giống, hoặc không so sánh |
| Trọng số | Thuộc tính này nặng bao nhiêu trong điểm |
| Bắt buộc | Bản ghi thiếu nó sẽ bị từ chối |
| Dùng để tìm bản ghi trùng và tra cứu | Biến thuộc tính thành khoá: các bản ghi cùng giá trị được so sánh với nhau, và hệ thống khác tra cứu được theo giá trị này |

**Kiểm tra giá trị** loại những giá trị không thể đúng: theo định dạng, độ dài tối
đa, mẫu, danh sách giá trị cho phép, hoặc [danh mục mã](#danh-mục-mã). Giá trị
không đạt vẫn hiện nhưng không được dùng.

**Các từ bỏ qua khi so sánh** được bỏ ra trước khi so. Với nhà cung cấp, đó là
những từ như `công ty`, `tnhh` và `co ltd`, nhờ vậy Công ty TNHH Hoa Sen và Hoa
Sen Co., Ltd được xem là cùng tên.

Hãy chọn ít nhất một khoá mà gần như bản ghi nào cũng có. Những bản ghi không chung
khoá nào thì không bao giờ được so sánh, dù giống nhau đến đâu.

## Khi nào thì gộp

Bốn con số quyết định việc này. Cách tính điểm nằm ở
[Nguyên lý hoạt động](how-it-works.md#4-chấm-điểm-từng-cặp).

| Thiết lập | Khách hàng | Ý nghĩa |
| --- | --- | --- |
| Tự gộp từ điểm | 0,92 | Từ mức này trở lên, cặp được tự gộp |
| khi có đủ trọng số | 0,70 | với ít nhất chừng này bằng chứng |
| Chuyển cho người duyệt từ điểm | 0,65 | Từ mức này trở lên, người duyệt được hỏi |
| khi có đủ trọng số | 0,50 | với ít nhất chừng này bằng chứng |

Với khách hàng, trọng số là tên 0,40, email 0,35 và điện thoại 0,25. Vì vậy tên
cộng email (0,75) đủ để tự gộp, còn tên cộng số điện thoại (0,65) thì không.

- Quá nhiều câu hỏi hiển nhiên ở trang Nghi trùng: giảm điểm tự gộp, mỗi lần một ít.
- Có lần gộp nhầm: tăng trọng số cần có để tự gộp, hoặc giảm trọng số của thuộc tính gây ra nó.
- Quá nhiều câu hỏi vô ích: tăng điểm chuyển cho người duyệt.

"Tìm cả bản ghi trùng có khoá bị gõ sai" so sánh nhiều cặp hơn và tìm được nhiều
hơn. Đổi lại, việc nạp chậm đi khoảng một phần tư; xem
[hiệu năng](performance.md#tìm-cả-khi-gõ-sai).

## Thử trước khi lưu

**Xem trước tác động** thử mô hình mới trên tối đa 2.000 bản ghi ngẫu nhiên và cho
biết bao nhiêu cặp sẽ đổi kết quả. Xem xong mới lưu được.

Mỗi lần lưu tạo một phiên bản mới, và mọi bản ghi được so khớp lại ở chế độ nền.
Những bản ghi đã gộp vẫn ở cùng nhau, vì có thể đã có nơi dựa vào chúng. Muốn quay
lại, hãy mở một phiên bản cũ ở cuối trang rồi lưu nó.

## Danh mục mã

Mỗi nguồn viết cùng một thứ theo cách khác nhau: `VN`, `Vietnam`, `084`. Mỗi danh
mục ở trang **Danh mục mã** chứa các mã chuẩn và cách từng nguồn viết chúng.

1. Tạo danh mục, ví dụ `country`, cùng các mã chuẩn.
2. Ở trang Mô hình, chọn danh mục này trong phần kiểm tra của một thuộc tính.
3. Nạp bản ghi. Mã chưa ai ánh xạ sẽ hiện ở mục "Đang chờ ánh xạ", kèm số bản ghi.
4. Ánh xạ chúng. Các bản ghi tự được cập nhật.

## Liên kết giữa các miền

Một khách hàng có thể là người liên hệ của một nhà cung cấp. Hãy thêm vào mô hình
một liên kết gồm nhãn, tên và miền mà nó trỏ tới. Sau đó các nguồn gửi liên kết
kèm theo bản ghi; xem [hướng dẫn tích hợp](integration.md#nạp-bản-ghi). Liên kết tự
đi theo khi bản ghi được gộp hay tách.

## Đo chất lượng quy tắc

Muốn biết quy tắc tốt hay không, chỉ có cách so chúng với con người. Trang **Chất
lượng** làm việc này:

1. Quản trị viên lấy một mẫu, tối đa 150 cặp: gồm cặp tự gộp, cặp phải hỏi và cặp để riêng.
2. Người duyệt gán nhãn từng cặp là một hay khác nhau. Điểm được giấu đi để không ảnh hưởng tới họ. Nhãn không gộp bản ghi nào.
3. Trang này cho biết quy tắc khớp với con người đến đâu.

| Chỉ số | Ý nghĩa | Thế nào là tốt |
| --- | --- | --- |
| Lần tự gộp là đúng | Trong mọi lần gộp không qua con người, bao nhiêu là đúng | Càng gần 100% càng tốt |
| Cặp trùng thật được tự gộp | Quy tắc đỡ việc cho con người được bao nhiêu | Cao, nhưng không được đánh đổi bằng chỉ số đầu |
| Cặp trùng thật được tự gộp hoặc chuyển cho người duyệt | Tìm ra được bao nhiêu | Cao |
| Cặp đã so sánh phải chuyển cho người duyệt | Con người còn phải làm bao nhiêu | Thấp |

Những cặp không chung khoá nào không có trong mẫu. Trang này không cho biết có bao
nhiêu bản ghi trùng chưa từng được so sánh.

**Đề xuất từ các quyết định đã có** tìm trọng số và ngưỡng tốt hơn. Cách này học từ
một nửa số nhãn và quyết định, rồi thử trên nửa còn lại. Cần 60 cặp, mỗi loại câu
trả lời ít nhất 10 cặp. Không có gì thay đổi cho tới khi bạn đồng ý.

## Phương pháp thống kê

Trọng số đặt bằng tay coi mọi cái tên như nhau. Nhưng hai người cùng tên Nguyễn Văn
An thì ít ý nghĩa hơn hai người cùng một cái tên hiếm. Phương pháp thống kê, có tên
là Fellegi-Sunter, tính đến điều này. Nó học từ các bản ghi đang lưu:

- các giá trị của **cùng một** người trùng nhau thường xuyên đến đâu,
- các giá trị của **hai người khác nhau** tình cờ trùng nhau thường xuyên đến đâu,
- giá trị nào phổ biến và vì vậy ít ý nghĩa hơn.

Từ đó tính ra xác suất hai bản ghi là một. Ở trang Nghi trùng, mỗi thuộc tính khi
đó sẽ ủng hộ hoặc phản đối, tính bằng bit: mỗi bit làm tỷ lệ cược tăng gấp đôi.

Cần ít nhất 500 bản ghi để huấn luyện, và một mẫu đã gán nhãn từ 60 cặp để đánh
giá. Bấm **Huấn luyện phương pháp thống kê** ở trang Chất lượng, và chỉ dùng kết
quả nếu bảng so sánh cho thấy nó tốt hơn trên dữ liệu của bạn.

## Thêm một miền dữ liệu

Chọn **Tạo miền dữ liệu khác** ở cuối trang Mô hình. Hãy bắt đầu với ít thuộc tính,
nạp một tệp nhỏ, quyết định vài cặp nghi trùng rồi chỉnh dần.

Nếu muốn đóng gói miền cùng chương trình, hãy thêm một tệp JSON vào
[`models/`](../../models/customer.json), hoặc trỏ `MDM_MODELS_DIR` tới thư mục của
bạn. Tệp chỉ được đọc một lần, khi miền chưa tồn tại. Từ đó về sau phiên bản trong
cơ sở dữ liệu mới có hiệu lực.
