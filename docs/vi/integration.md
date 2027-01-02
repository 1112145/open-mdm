# Hướng dẫn tích hợp

## Khoá API

Quản trị viên tạo khoá ở trang Quản trị. Gửi khoá trong header `Authorization:
Bearer mdm_...`. Khoá có ghi nguồn chỉ được nạp bản ghi của nguồn đó. Khoá không ghi
nguồn chỉ được đọc.

Nếu muốn hỏi dữ liệu bằng Claude, ChatGPT hoặc Gemini, xem [Trợ lý AI](assistants.md).
Trợ lý cũng [làm được phần lớn những việc trong trang này](assistants.md#kết-nối-hệ-thống-khác).

## Nạp bản ghi

| Nhu cầu | Lệnh gọi |
| --- | --- |
| Tối đa 1.000 bản ghi, có kết quả ngay | `POST /api/v1/domains/{domain}/records` |
| Tệp lớn, tối đa 200 MB | `POST /api/v1/domains/{domain}/loads`, sau đó `GET /api/v1/jobs/{id}` |

```json
{"records": [{
  "source": "crm", "source_id": "c-17", "updated_at": "2026-12-01T08:00:00Z",
  "attributes": {"name": "Nguyễn Văn An", "email": "an@example.com"},
  "links": [{"type": "contact_of", "source": "erp", "source_id": "s-3"}]
}]}
```

- Mỗi bản ghi thay cho những gì nguồn đã gửi trước đó với cùng `source_id`, nên lần nào cũng phải gửi đủ mọi thuộc tính.
- Gửi lại đúng bản ghi cũ thì không có gì thay đổi. Bản có `updated_at` cũ hơn bị bỏ qua.
- Không gửi `links` thì giữ nguyên các liên kết đang lưu; gửi `[]` để xoá chúng. Bản ghi đích có thể đến sau.
- `/records` nhận tất cả hoặc không nhận bản ghi nào. `/loads` để riêng các dòng lỗi và nạp phần còn lại.

## Tra cứu bản ghi chuẩn

```
GET /api/v1/domains/customer/lookup?source=crm&source_id=c-17
GET /api/v1/domains/customer/lookup?attribute=email&value=an@example.com
GET /api/v1/golden/{id}
```

Tra cứu theo giá trị dùng được với các thuộc tính đã chọn "Dùng để tìm bản ghi trùng
và tra cứu" trong mô hình. Mã của một bản ghi đã gộp vào bản ghi khác sẽ dẫn tới bản
ghi còn lại.

## Theo dõi thay đổi

`GET /api/v1/changes?after=0&limit=1000` trả về các sự kiện theo thứ tự. Hãy lưu
`next` và gửi lại nó làm `after` ở lần sau. Không có sự kiện nào được thêm vào trước
vị trí bạn đã thấy.

```json
{"items": [{"position": 41, "entity_type": "customer", "golden_id": "...", "version": 3,
  "kind": "updated", "at": "...", "attributes": {"name": "..."}}], "next": 41}
```

`attributes` là giá trị tại lúc bạn hỏi, không phải tại lúc xảy ra sự kiện. Các loại
sự kiện gồm:

| Loại | Ý nghĩa |
| --- | --- |
| `created` | Có bản ghi chuẩn mới |
| `updated` | Giá trị của nó thay đổi |
| `merged` | Nó đã trở thành một phần của bản ghi ghi trong `merged_into` |
| `deleted` | Nó không còn nữa, ví dụ sau khi xoá sạch; hãy xoá bản sao của bạn |

## Webhook

Webhook nhận đúng các sự kiện trên, dạng `{"items": [...]}`, tối đa 100 sự kiện mỗi
lần gửi. Lưu xong thì trả về mã 2xx bất kỳ. Nếu không, hoặc nếu trả về chuyển hướng,
các sự kiện đó được gửi lại sau 2, 4, 8 giây và lâu dần, tối đa cách nhau một giờ;
các sự kiện sau phải chờ. Vì vậy bạn có thể nhận một sự kiện hai lần: hãy bỏ qua vị
trí đã xử lý.

Kiểm tra chữ ký trước khi tin một yêu cầu:

```python
import hashlib, hmac, time

def genuine(secret: str, header: str, body: bytes) -> bool:
    parts = dict(p.split("=", 1) for p in header.split(","))  # Mdm-Signature
    want = hmac.new(secret.encode(), parts["t"].encode() + b"." + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(want, parts["v1"]) and abs(time.time() - int(parts["t"])) < 300
```

## Toàn bộ API

Danh sách đầy đủ các đường dẫn API, kèm ai được dùng, là bảng `routes` trong
[`internal/api/api.go`](../../internal/api/api.go).
