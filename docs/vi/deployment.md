# Hướng dẫn triển khai

open-mdm gồm một chương trình và một cơ sở dữ liệu PostgreSQL. Chương trình không
lưu tệp nào, nên chỉ cần sao lưu cơ sở dữ liệu, và có thể chạy nhiều bản của chương
trình trên cùng một cơ sở dữ liệu.

## Cần chuẩn bị

- PostgreSQL 16 trở lên, có một cơ sở dữ liệu dành riêng cho open-mdm
- Một reverse proxy lo phần HTTPS, ví dụ Caddy, nginx hoặc bộ cân bằng tải của nhà cung cấp đám mây
- Một dịch vụ đăng nhập hỗ trợ OpenID Connect hoặc OAuth 2.0

Mỗi bản phát hành có một image tại `ghcr.io/1112145/open-mdm`, gắn thẻ theo phiên
bản. Nếu registry không cho tải, hãy chạy `docker login ghcr.io` với token được đọc
package, hoặc tự dựng image bằng `docker build`.

```sh
docker run -d --name open-mdm --restart unless-stopped \
  -p 127.0.0.1:8080:8080 -p 127.0.0.1:9090:9090 \
  --env-file /etc/open-mdm.env ghcr.io/1112145/open-mdm:v0.3.1
```

## Các thiết lập

| Biến | Mặc định | Ý nghĩa |
| --- | --- | --- |
| `DATABASE_URL` | bắt buộc | Chuỗi kết nối PostgreSQL |
| `MDM_ADDR` | `127.0.0.1:8080` | Địa chỉ lắng nghe |
| `MDM_METRICS_ADDR` | `127.0.0.1:9090` | Địa chỉ của số liệu Prometheus |
| `MDM_MODELS_DIR` | có sẵn | Thư mục chứa định nghĩa miền dữ liệu ban đầu, dùng thay cho `models/` |
| `MDM_PUBLIC_URL` | bắt buộc để đăng nhập | Địa chỉ người dùng truy cập, ví dụ `https://mdm.example.com` |
| `MDM_OIDC_ISSUER` | | Issuer của nhà cung cấp OpenID Connect |
| `MDM_OAUTH_AUTH_URL`, `_TOKEN_URL`, `_USERINFO_URL` | | Các địa chỉ của nhà cung cấp OAuth 2.0 thuần, dùng thay cho issuer |
| `MDM_OAUTH_CLIENT_ID`, `_CLIENT_SECRET` | | Thông tin nhà cung cấp cấp cho open-mdm |
| `MDM_OAUTH_SCOPES` | `openid email profile` khi có issuer | Các scope cần xin, cách nhau bằng dấu cách |
| `MDM_OAUTH_SUBJECT_FIELD`, `_EMAIL_FIELD`, `_NAME_FIELD` | tên thường gặp | Các trường trong thông tin người dùng, cho OAuth 2.0 thuần |
| `MDM_ADMIN_EMAILS` | | Các quản trị viên, cách nhau bằng dấu phẩy |
| `MDM_DEFAULT_ROLE` | không có | Vai trò của người mới: `viewer`, `steward` hoặc để trống |
| `MDM_SESSION_LIFE` | `12h` | Một lần đăng nhập kéo dài bao lâu |
| `MDM_INSECURE_NO_AUTH` | `false` | `true` cho mọi người vào với quyền quản trị viên; chỉ dùng trên máy cá nhân |

## HTTPS

Đặt proxy phía trước và không để bên ngoài truy cập được cổng 8080. Proxy phải
chuyển nguyên header `Host`: open-mdm so nó với trang đã gửi yêu cầu, và từ chối mọi
thay đổi do trang web khác gửi tới. Với Caddy, chỉ cần:

```
mdm.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

nginx cần thêm `proxy_set_header Host $host;`, và `client_max_body_size 200m;` để
nhập được tệp lớn.

Chỉ khi open-mdm có địa chỉ công khai thì mới dùng được từ Claude, ChatGPT hay Gemini.
Những điều cần thêm nằm ở mục [Máy chủ cần có](assistants.md#máy-chủ-cần-có).

## Đăng nhập

Đăng ký open-mdm với nhà cung cấp như một ứng dụng web, với địa chỉ chuyển hướng
`https://mdm.example.com/auth/callback`. Sau đó đặt:

```sh
MDM_PUBLIC_URL=https://mdm.example.com
MDM_OAUTH_CLIENT_ID=...
MDM_OAUTH_CLIENT_SECRET=...
MDM_ADMIN_EMAILS=lan@example.com
```

Người đăng nhập lần đầu chưa có quyền gì cho tới khi quản trị viên cấp vai trò, trừ
khi `MDM_DEFAULT_ROLE` là `viewer` hoặc `steward`. Người có email trong
`MDM_ADMIN_EMAILS` trở thành quản trị viên ở mỗi lần đăng nhập; đây cũng là cách vào
lại khi không còn quản trị viên nào. Chỉ khai báo email nếu nhà cung cấp bảo đảm
người dùng thật sự sở hữu địa chỉ họ khai.

**OpenID Connect** chỉ cần issuer. Phần còn lại được tự tìm, nên nhà cung cấp nào
theo đúng chuẩn đều dùng được mà không phải sửa code.

| Nhà cung cấp | `MDM_OIDC_ISSUER` | Nơi đăng ký ứng dụng |
| --- | --- | --- |
| Keycloak | `https://sso.example.com/realms/<realm>` | Clients, Create client: OpenID Connect, bật client authentication, chỉ dùng standard flow |
| Microsoft Entra ID | `https://login.microsoftonline.com/<tenant id>/v2.0` | App registrations, nền tảng "Web", chỉ tài khoản trong tổ chức này |
| Google | `https://accounts.google.com` | Google Auth Platform, Clients: "Web application" |
| Nhà cung cấp khác | Phần địa chỉ đứng trước `/.well-known/openid-configuration` | |

- **Keycloak:** đánh dấu email là đã xác minh. Email quản trị viên chưa xác minh thì không có quyền.
- **Microsoft Entra ID:** dùng mã tenant của bạn. `common` và `organizations` không dùng được. Nếu tài khoản không có email, đặt `MDM_OAUTH_EMAIL_FIELD=preferred_username` để dùng tên đăng nhập thay thế.
- **Google:** ai có tài khoản Google cũng đăng nhập được, nên hãy để trống `MDM_DEFAULT_ROLE`, hoặc giới hạn ứng dụng trong tổ chức của bạn ở phần cài đặt của Google.

Những gì đã thử ngày 29 tháng 12 năm 2026:

| Nhà cung cấp | Đã thử |
| --- | --- |
| Keycloak 26.8 | Mọi thứ, bằng trình duyệt qua HTTPS sau Caddy: đăng nhập, quản trị viên theo email, email chưa xác minh, người chưa có vai trò, đổi vai trò, đăng xuất, và yêu cầu do trang web khác gửi |
| Microsoft Entra ID, Google | Đọc cấu hình của nhà cung cấp và chuyển người dùng tới trang đăng nhập. Chưa đăng nhập trọn vẹn bằng tài khoản thật |

**OAuth 2.0 thuần**, dành cho nhà cung cấp không có OpenID Connect, cần ba địa chỉ.
Ví dụ với GitHub:

```sh
MDM_OAUTH_AUTH_URL=https://github.com/login/oauth/authorize
MDM_OAUTH_TOKEN_URL=https://github.com/login/oauth/access_token
MDM_OAUTH_USERINFO_URL=https://api.github.com/user
MDM_OAUTH_SCOPES=read:user
```

Thông tin người dùng phải là một đối tượng JSON. open-mdm đọc mã người dùng từ `sub`
hoặc `id`, địa chỉ từ `email` và tên từ `name` hoặc `login`. Nếu nhà cung cấp dùng
trường khác, hãy đặt `MDM_OAUTH_SUBJECT_FIELD`, `MDM_OAUTH_EMAIL_FIELD` và
`MDM_OAUTH_NAME_FIELD`. Mã người dùng không bao giờ được thay đổi hay cấp lại cho
người khác.

Đăng xuất chỉ kết thúc phiên trong open-mdm, không kết thúc phiên ở nhà cung cấp.
Trên máy dùng chung, hãy đăng xuất cả ở đó, nếu không người sau có thể đăng nhập mà
không cần mật khẩu. Muốn đổi sang người khác thì chọn **Đăng nhập bằng tài khoản
khác**: open-mdm yêu cầu nhà cung cấp hiện lại trang đăng nhập (`prompt=login` của
OpenID Connect). Nhà cung cấp không có OpenID Connect có thể bỏ qua yêu cầu này.

Nếu chứng chỉ của nhà cung cấp do một tổ chức nội bộ cấp, hãy trỏ `SSL_CERT_FILE` tới
tệp chứa chứng chỉ của tổ chức đó. Tệp này thay cho danh sách có sẵn, nên hãy thêm cả
các tổ chức công khai vào nếu bạn gửi webhook tới địa chỉ công khai.

Đổi vai trò có hiệu lực từ yêu cầu kế tiếp của người đó. Người bị gỡ khỏi nhà cung cấp
vẫn giữ phiên đang mở cho tới khi hết hạn (`MDM_SESSION_LIFE`, mặc định 12 giờ); đặt
vai trò của họ thành "Không có quyền" để chặn ngay.

## Thông tin bí mật

Có hai thông tin bí mật: client secret và mật khẩu cơ sở dữ liệu trong
`DATABASE_URL`. Hãy để chúng trong tệp mà chỉ dịch vụ này đọc được, hoặc trong kho bí
mật của nền tảng, không bao giờ để trong repository hay image. Khoá API và phiên đăng
nhập chỉ được lưu dạng băm. Khoá ký của webhook được lưu nguyên vì cần dùng để ký, nên
hãy coi các bản sao lưu là thông tin mật.

## PostgreSQL

Để dùng thử thì cấu hình mặc định là đủ. Với hàng triệu bản ghi, tối thiểu hãy đặt:

```
shared_buffers = 25% of memory
max_wal_size = 8GB
```

Kết nối trực tiếp, hoặc qua pooler ở chế độ session.

## Sao lưu

```sh
pg_dump -Fc -f mdm-$(date +%F).dump "$DATABASE_URL"
```

Chạy mỗi ngày và chép tệp sang nơi khác. Có thể chạy khi open-mdm đang hoạt động. Nếu
không thể chấp nhận mất một ngày dữ liệu, hãy thêm lưu trữ liên tục, hoặc dùng dịch vụ
PostgreSQL có khôi phục theo thời điểm.

## Khôi phục

1. Dừng open-mdm.
2. Tạo một cơ sở dữ liệu trống rồi nạp dữ liệu vào:

   ```sh
   createdb mdm_restored
   pg_restore --exit-on-error -j 4 -d mdm_restored mdm-2026-12-26.dump
   ```

3. Trỏ `DATABASE_URL` tới đó, khởi động open-mdm và kiểm tra `/readyz` trả về `ok`.
4. Tra vài bản ghi bạn biết, và xem các mục mới nhất ở Quản trị, Nhật ký thao tác.
5. Làm lại mọi lần xoá sạch đã thực hiện sau thời điểm sao lưu. Bản sao lưu làm những người đó xuất hiện lại.
6. Báo các hệ thống đang đọc luồng thay đổi bắt đầu lại từ vị trí 0. Sự kiện mới dùng lại những vị trí đã cấp sau thời điểm sao lưu, nên hệ thống nào đọc tiếp từ vị trí cũ sẽ bỏ sót chúng.

Quy trình này đã được thực hiện ngày 26 tháng 12 năm 2026 với phiên bản 0.1.0: một bản
sao lưu gồm 506 bản ghi nguồn, giá trị đã sửa, liên kết, nhãn và khoá được khôi phục
vào cơ sở dữ liệu trống; nội dung từng bảng được so và giống hệt; bản khôi phục trả
lời tra cứu và nhận được bản ghi mới. Hãy tập làm với dữ liệu của chính bạn trước khi
trông cậy vào nó, và lặp lại mỗi quý.

## Nâng cấp

1. Đọc ghi chú phát hành và sao lưu.
2. Dừng mọi bản open-mdm đang chạy.
3. Khởi động phiên bản mới. Nó tự cập nhật cơ sở dữ liệu trước khi nhận yêu cầu.

Muốn quay lại thì chỉ có cách khôi phục bản sao lưu. Các tác vụ nền chạy tiếp từ chỗ
dừng.

## Tình trạng và giám sát

| Địa chỉ | Ý nghĩa |
| --- | --- |
| `:8080/healthz` | Chương trình đang chạy |
| `:8080/readyz` | Cơ sở dữ liệu cũng trả lời |
| `:9090/metrics` | Số liệu cho Prometheus, không chứa dữ liệu cá nhân |

Cổng 9090 không cần đăng nhập, nên chỉ mở cho hệ thống giám sát của bạn. Khi không
chạy bằng image, nó lắng nghe ở `127.0.0.1:9090`; đổi bằng `MDM_METRICS_ADDR`.

Các cảnh báo nên có:

```yaml
groups:
  - name: open-mdm
    rules:
      - alert: OpenMdmDown
        expr: up{job="open-mdm"} == 0
        for: 2m
      - alert: OpenMdmErrors
        expr: sum(rate(mdm_http_request_seconds_count{status=~"5.."}[5m])) > 0.1
        for: 5m
      - alert: OpenMdmSlowLookups
        expr: histogram_quantile(0.99, sum by (le) (rate(mdm_http_request_seconds_bucket{route=~".*(lookup|golden/.id.)"}[5m]))) > 0.05
        for: 10m
      - alert: OpenMdmJobFailed
        expr: mdm_jobs_failed_last_day > 0
      - alert: OpenMdmJobStuck
        expr: mdm_jobs_open > 0 and rate(mdm_records_loaded_total[15m]) == 0
        for: 15m
      - alert: OpenMdmWebhookBehind
        expr: mdm_webhook_backlog > 10000
        for: 15m
      - alert: OpenMdmReviewsPileUp
        expr: mdm_reviews_pending > 5000
        for: 1d
```

`mdm_records_loaded_total` đếm riêng theo từng tiến trình. Nếu chạy nhiều bản, hãy
cộng lại.

## Dữ liệu cá nhân

- Trong mỗi bản ghi, quản trị viên có thể xuất mọi thứ đang lưu về nó, hoặc xoá sạch nó cùng các nguồn và lịch sử. Nhật ký thao tác ghi lại rằng việc này đã xảy ra, nhưng không ghi giá trị nào.
- Hãy báo cả các hệ thống nguồn. Nguồn nào còn lưu người đó sẽ gửi lại ở lần nạp sau.
- Các dòng bị từ chối khi nhập được xoá sau 7 ngày.
- Trợ lý AI ban đầu tắt. Khi quản trị viên bật, những gì trợ lý đọc được gửi tới công ty cung cấp trợ lý. Xem [Bảo mật và riêng tư](assistants.md#bảo-mật-và-riêng-tư).
- Bản sao lưu còn giữ những người đã xoá sạch cho tới khi hết hạn. Hãy chọn thời gian lưu cho phù hợp.
