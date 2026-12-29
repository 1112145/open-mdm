# Hiệu năng

Đo ngày 26 tháng 12 năm 2026 với phiên bản 0.1.0 trên một máy ảo: 4 nhân Intel Xeon
2,1 GHz, 15 GB bộ nhớ, PostgreSQL 16 chạy cùng máy với `shared_buffers = 4GB` và
`max_wal_size = 8GB`.

Dữ liệu được sinh ra: tên tiếng Việt, 30% bản ghi lặp lại một khách hàng trước đó, và
một phần trong số đó bị gõ sai hoặc thiếu giá trị.

## Nạp và tra cứu

| | 1 triệu bản ghi | 10 triệu bản ghi |
| --- | --- | --- |
| Dung lượng cơ sở dữ liệu | 1,8 GB | 17 GB |
| Tra theo mã bản ghi chuẩn, trung vị và phân vị 99 | 0,54 và 1,0 ms | 0,71 và 1,6 ms |
| Tra theo mã của nguồn | 0,12 và 0,32 ms | 0,25 và 0,76 ms |
| Tra theo email | 0,19 và 0,42 ms | 0,32 và 0,85 ms |
| Tìm văn bản gồm tên và email | 6,7 và 15,9 ms | 58 và 147 ms |
| Tìm văn bản với một tên phổ biến | 8,0 và 57 ms | 77 ms và 2,0 s |

Thời gian đo tại lớp lưu trữ, gọi lần lượt từng lệnh, không tính HTTP. Tra cứu đạt
mục tiêu 10 ms và còn dư nhiều. Từ hệ thống khác, hãy dùng tra cứu chứ đừng dùng tìm
văn bản.

Tốc độ nạp phụ thuộc vào việc cơ sở dữ liệu có nằm vừa trong bộ nhớ hay không:

| Số bản ghi đã có | Số bản ghi nạp mỗi giây |
| --- | --- |
| Đến 100.000 | 10.591 |
| Đến 1 triệu, trung bình | 7.136 |
| Từ 1 đến 6 triệu | 5.700 đến 6.700 |
| Từ 9 đến 10 triệu, cơ sở dữ liệu lớn hơn bộ nhớ | 700 đến 800 |

Các số liệu trên 1 triệu kém chính xác hơn, vì lúc đó có các bài kiểm thử chạy trên
cùng máy, và bộ nạp được cải tiến khi đã tới 8 triệu.

**Mục tiêu 10.000 bản ghi mỗi giây chỉ đạt được với cơ sở dữ liệu nhỏ trên máy này,
và tốc độ nạp giảm mạnh khi cơ sở dữ liệu lớn hơn bộ nhớ.** Với 10 triệu bản ghi,
chúng tôi ước tính cần máy chủ cơ sở dữ liệu có ít nhất 32 GB bộ nhớ. Điều này chưa
được thử. Khi vượt quá bộ nhớ, phần lớn thời gian dành cho việc đọc chỉ mục
`match_keys` từ đĩa. Khi còn trong bộ nhớ, chương trình và cơ sở dữ liệu chia nhau
bốn nhân gần như đều nhau, nên tách riêng máy chủ cơ sở dữ liệu cũng sẽ có ích. Tắt
việc tìm khi gõ sai giúp nhanh thêm khoảng một phần ba. Bản nền móng ban đầu nạp
khoảng 530 bản ghi mỗi giây.

## Tìm cả khi gõ sai

`typo_blocking` so sánh thêm những bản ghi chỉ chung chữ cái đầu của tên và một nửa
email hoặc số điện thoại. Với 100.000 bản ghi:

| | Tắt | Bật |
| --- | --- | --- |
| Cặp trùng thật được gộp hoặc chuyển cho người duyệt | 95,8% | 98,4% |
| Số cặp phải so sánh | 34.807 | 297.739 |
| Tốc độ nạp | 13.035 bản ghi/s | 9.539 bản ghi/s |

## Chất lượng so khớp trên dữ liệu sinh ra

Ở mức 1 triệu bản ghi, 99,998% số cặp đã gộp là đúng, 75,6% số cặp trùng thật được tự
gộp, và 80.875 cặp chờ người duyệt. Ở mức 10 triệu, 99,95% số cặp đã gộp là đúng, có
lẽ vì khi đó nhiều người tình cờ giống nhau hơn. Lỗi sinh ra bằng máy đơn giản hơn
lỗi thật. Chỉ một mẫu gán nhãn từ dữ liệu của chính bạn, ở trang Chất lượng, mới cho
biết quy tắc hoạt động thế nào với bạn.

## Đo lại

Công cụ từ chối chạy trên cơ sở dữ liệu đã có bản ghi.

```sh
createdb bench
DATABASE_URL=postgres://localhost/bench go run ./cmd/mdm-bench -records 1000000
```
