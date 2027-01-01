# Trợ lý AI

open-mdm là một máy chủ từ xa theo chuẩn [Model Context Protocol](https://modelcontextprotocol.io)
(MCP), chuẩn giúp trợ lý AI dùng được các hệ thống khác. Mỗi người kết nối
Claude, ChatGPT hoặc Gemini của mình rồi hỏi, ví dụ "Những hệ thống nào đang có
khách hàng với số điện thoại 090 123 4567?" hoặc "Giải thích mười cặp có khả năng
trùng cao nhất."

Trong tài liệu này, `https://mdm.example.com` là địa chỉ open-mdm của bạn. Địa chỉ
thật có ở trang **Trợ lý AI**, sẵn để chép. Tên các nút là tên các hãng dùng vào
tháng 12 năm 2026 và thỉnh thoảng có thay đổi.

## Trợ lý làm được gì

Trợ lý dùng tài khoản của người đã kết nối nó. Trợ lý thấy đúng những gì người đó
được xem, không hơn.

| Vai trò | Trợ lý làm được |
| --- | --- |
| Người xem | Tìm và đọc bản ghi chuẩn cùng nguồn và lịch sử, các cặp nghi trùng, chất lượng so khớp và danh mục mã |
| Người duyệt | Thêm: xem các lần nạp và những dòng bị từ chối |
| Người duyệt, nếu cho phép thay đổi | Thêm: quyết định các cặp nghi trùng, tách bản ghi, sửa giá trị chuẩn và ánh xạ mã |
| Quản trị viên | Thêm: đọc nhật ký thao tác |

Không trợ lý nào nạp, xoá, xuất hay xoá sạch bản ghi được, đổi được mô hình, gán
nhãn cho báo cáo chất lượng, hay quản lý được người dùng, khoá và webhook.

Quyết định của trợ lý có giá trị như quyết định của chính người đó. Lịch sử bản
ghi ghi tên cả hai, ví dụ "lan@example.com (qua Claude)", và lần gộp nào sai vẫn
tách lại được.

## Bật tính năng

Tính năng này tắt cho tới khi quản trị viên bật. Trợ lý làm việc thay cho một
người, nên trước hết phải thiết lập [đăng nhập](deployment.md#đăng-nhập).

1. Đọc mục [Bảo mật và riêng tư](#bảo-mật-và-riêng-tư). Dữ liệu cá nhân sẽ rời khỏi máy chủ của bạn.
2. Mở trang **Quản trị** và tìm mục **Trợ lý AI**.
3. Đánh dấu các trợ lý được phép kết nối.
   - **Claude**, **ChatGPT** và **Gemini** là dịch vụ của Anthropic, OpenAI và Google.
   - **Ứng dụng trên máy tính** dành cho các chương trình như Claude Code và Gemini CLI. open-mdm không phân biệt được các chương trình này, nên chỉ đánh dấu khi thật sự cần.
4. Quyết định về mục **Cho phép trợ lý thay đổi**. Nếu tắt, trợ lý chỉ được đọc. Nếu bật, mỗi người duyệt vẫn tự chọn lại lúc kết nối.
5. Bấm **Lưu**. Địa chỉ dành cho trợ lý hiện ra bên dưới, ví dụ `https://mdm.example.com/mcp`.

### Máy chủ cần có

- **Địa chỉ công khai qua HTTPS, cổng 443**, với chứng chỉ của một tổ chức công khai và đủ chuỗi chứng chỉ. Claude, ChatGPT và Gemini kết nối từ máy chủ của hãng, nên địa chỉ chỉ dùng được trong mạng nội bộ là không đủ.
- **`MDM_PUBLIC_URL`** phải đúng là địa chỉ mọi người dùng. Trợ lý sẽ từ chối nếu câu trả lời của trang ghi một địa chỉ khác.
- **Proxy phải chuyển tiếp header `Host` và `Authorization`.** Các đường dẫn cần dùng là `/mcp`, `/oauth/` và `/.well-known/`.
- **Không đặt lớp chống bot trước các đường dẫn này.** Các dịch vụ như Cloudflare có thể nhầm máy chủ của trợ lý là bot và trả về trang xác minh. Hãy tạo ngoại lệ cho các đường dẫn trên, hoặc cho địa chỉ của các hãng: [Anthropic](https://platform.claude.com/docs/en/api/ip-addresses), [OpenAI](https://developers.openai.com/api/docs/guides/ip-addresses), và của Google là `108.177.64.0/20`, `142.250.88.0/22`, `172.217.80.0/20`, `192.178.20.0/22`, `192.179.0.0/20`, `74.125.232.0/24`, `136.121.40.0/21`.

Kiểm tra từ một máy tính nằm ngoài mạng của bạn:

```sh
curl -i -X POST https://mdm.example.com/mcp
```

Câu trả lời phải bắt đầu bằng `401` và có dòng giống như sau:

```
WWW-Authenticate: Bearer resource_metadata="https://mdm.example.com/.well-known/oauth-protected-resource/mcp", scope="mdm.read"
```

Nếu nhận được `404` kèm "AI assistants are turned off here" thì chưa có trợ lý nào
được bật. Nếu nhận được một trang HTML thì câu trả lời đến từ proxy, không phải từ
open-mdm.

## Claude

Dùng được với gói Free, Pro, Max, Team và Enterprise. Gói Free thêm được một kết
nối riêng. Kết nối trên trình duyệt xong thì dùng được cả trong ứng dụng Claude
trên máy tính và điện thoại.

### Cho cá nhân (Free, Pro và Max)

1. Mở [claude.ai/customize/connectors](https://claude.ai/customize/connectors), chọn **Add**, rồi **Add custom connector**.
2. Nhập tên, ví dụ `Open MDM`, và địa chỉ `https://mdm.example.com/mcp`. Chọn **Continue**.
3. Giữ nguyên các lựa chọn có chữ **Detected** rồi chọn **Add**.
4. Chọn **Connect**. open-mdm sẽ mở ra. Đăng nhập, xem Claude được làm gì rồi bấm **Cho phép**.
5. Trong một cuộc trò chuyện, chọn **+**, chọn **Connectors** và bật Open MDM.

Nút **Thêm vào Claude** ở trang **Trợ lý AI** mở thẳng bước 2 với tên và địa chỉ đã
điền sẵn. Bạn cũng có thể gửi cho mọi người liên kết sau. Địa chỉ trong đó phải
được mã hoá:

```
https://claude.ai/customize/connectors?modal=add-custom-connector&connectorName=Open%20MDM&connectorUrl=https%3A%2F%2Fmdm.example.com%2Fmcp
```

### Cho tổ chức (Team và Enterprise)

1. Chủ sở hữu (Owner) mở [Organization settings → Connectors](https://claude.ai/admin-settings/connectors), chọn **Add**, chọn mục thêm kết nối tuỳ chỉnh rồi **Web**, và nhập địa chỉ. Chọn **Continue** rồi **Add**.
2. Từng thành viên mở [Customize → Connectors](https://claude.ai/customize/connectors/yours), tìm Open MDM và chọn **Connect**. Mỗi người đăng nhập bằng tài khoản của mình.

### Claude Code

Quản trị viên phải bật **Ứng dụng trên máy tính**.

```sh
claude mcp add --transport http open-mdm https://mdm.example.com/mcp
```

Mở `claude`, gõ `/mcp`, chọn `open-mdm` và đăng nhập.

## ChatGPT

Bạn có tự thêm được máy chủ hay không tuỳ vào gói dịch vụ. Trong không gian làm
việc (workspace) còn tuỳ vào quản trị viên.

### Cho cá nhân

1. Mở [chatgpt.com/plugins](https://chatgpt.com/plugins) trên trình duyệt, chọn nút dấu cộng, rồi **Add custom MCP server**.
2. Nhập tên, ví dụ `Open MDM`, và mô tả. Ở mục **Connection**, chọn **Server URL** và nhập `https://mdm.example.com/mcp`.
3. Chọn **OAuth** cho phần xác thực.
4. Chọn **I understand and want to continue**, rồi **Create as a plugin**.
5. Cài plugin. open-mdm sẽ mở ra. Đăng nhập, xem ChatGPT được làm gì rồi bấm **Cho phép**.
6. Trong một cuộc trò chuyện, gõ `@`, chọn Open MDM và đặt câu hỏi.

ChatGPT hỏi lại bạn trước khi thay đổi bất cứ điều gì. Hai công cụ `search` và
`fetch` có đúng dạng ChatGPT cần cho deep research, nên bản ghi chuẩn có thể làm
nguồn tra cứu ở đó.

### Cho không gian làm việc

Quản trị viên mở trang quản trị và chọn **Plugins → Add → Create MCP plugin**. Các
giá trị giống như trên. Mỗi người đăng nhập bằng tài khoản của mình trong lần dùng
đầu tiên.

Sau khi cập nhật open-mdm hoặc đổi cài đặt, hãy mở plugin và chọn **Refresh**.
Trước lúc đó ChatGPT vẫn nhớ danh sách công cụ cũ.

## Gemini

### Ứng dụng Gemini

Google [mở tính năng này](https://support.google.com/gemini/answer/17209137) cho
tài khoản cá nhân của người từ 18 tuổi, không cho tài khoản của công ty hay trường
học. Theo Google, tính năng có ở Mỹ và bằng tiếng Anh. Một số tài khoản ở nơi khác
cũng đã có. Nếu không thấy **+ Custom** thì tài khoản của bạn chưa có.

1. Mở [gemini.google.com](https://gemini.google.com) trên trình duyệt của máy tính.
2. Chọn **Customize**, rồi **Connectors** và **+ Custom**. Với giao diện cũ, mở **Settings → Connected Apps** và chọn **Add a custom app**.
3. Nhập `https://mdm.example.com/mcp` vào ô **MCP Server URL**. Không cần mở phần cài đặt bổ sung. Chọn **Next** và chấp nhận thông báo.
4. Chọn **Connect**. open-mdm sẽ mở ra. Đăng nhập, xem Gemini được làm gì rồi bấm **Cho phép**. Cần làm xong trong 15 phút, nếu không Gemini báo phiên đã hết hạn.
5. Quay lại trang Gemini và chọn **Connect** lần nữa. Nếu bỏ qua bước này, Gemini không lưu kết nối.
6. Trong một cuộc trò chuyện, gõ `@`, chọn Open MDM và đặt câu hỏi.

Để gỡ, mở **More details** ở đó và chọn **Disconnect**, hoặc vào
[tài khoản Google](https://myaccount.google.com/linkedapps). Muốn xem Gemini gửi và
nhận những gì, dùng [chế độ nhà phát triển](https://gemini.google.com/devmode). Sau
khi cập nhật open-mdm, chọn **Sync schema** ở đó.

### Gemini Enterprise

Với sản phẩm này, Google cần client ID và mã bí mật.

1. Trong open-mdm, quản trị viên mở trang **Quản trị**, mục **Trợ lý AI**. Ở phần **Ứng dụng khác**, nhập tên `Gemini Enterprise` và redirect URI `https://vertexaisearch.cloud.google.com/oauth-redirect`, rồi bấm **Thêm ứng dụng**.
2. Giữ trang này mở. Mã bí mật chỉ hiện một lần.
3. Trong Google Cloud console, mở **Gemini Enterprise → Apps**, chọn ứng dụng, rồi **Connected Data Stores → New data store** và **Custom MCP Server**. Tổ chức của bạn phải cho phép loại kho dữ liệu này, và bạn cần vai trò Discovery Engine Editor.
4. Chọn **Add MCP server** và chép các giá trị:

   | Ô bên Google | Giá trị |
   | --- | --- |
   | MCP Server URL | `https://mdm.example.com/mcp` |
   | Authorization URL | `https://mdm.example.com/oauth/authorize` |
   | Token URL | `https://mdm.example.com/oauth/token` |
   | Client ID và Client Secret | Như open-mdm hiển thị |
   | Scopes | `mdm.read mdm.write`, hoặc chỉ `mdm.read` |
   | Enable PKCE Support | Bật |

5. Chọn **Verify Auth**, đăng nhập open-mdm và bấm **Cho phép**. Sau đó chọn **Continue**, nhập vị trí và tên, rồi chọn **Create**.
6. Khi kho dữ liệu đã hoạt động, mở **Actions**, chọn **Reload custom actions**, chọn những công cụ mọi người được dùng rồi chọn **Enable actions**. Ban đầu các công cụ đều tắt.

Google mô tả các bước này trong [Set up a custom MCP server](https://docs.cloud.google.com/gemini/enterprise/docs/connectors/custom-mcp-server/set-up-custom-mcp-server).
Với bản Business, quản trị viên nhập cùng các giá trị đó ở
**Settings & help → Manage team → Connected apps → Add MCP Server**
([hướng dẫn của Google](https://support.google.com/g/answer/17106276)).

### Gemini CLI và Antigravity

Với Gemini CLI, quản trị viên phải bật **Ứng dụng trên máy tính**. Sau đó chạy

```sh
gemini mcp add --transport http open-mdm https://mdm.example.com/mcp
```

và gõ `/mcp auth open-mdm` trong Gemini CLI.

Antigravity được tính là **Gemini** trong phần cài đặt. Trong ứng dụng, mở
**Plugins → Installed → MCP Servers**, chọn **+**, rồi **+ Custom**, nhập địa chỉ và
chọn **Authenticate**. Trong cửa sổ dòng lệnh, dùng
`agy mcp add open-mdm https://mdm.example.com/mcp`, rồi gõ `/mcp` trong chương trình.

## Ứng dụng khác

Ứng dụng nào hỗ trợ máy chủ MCP từ xa với OAuth đều kết nối được.

- **Ứng dụng chạy trên máy tính của người dùng**, như trình soạn mã, chỉ cần địa chỉ. Quản trị viên phải bật **Ứng dụng trên máy tính**.
- **Ứng dụng trên internet** phải được thêm ở trang **Quản trị**, mục **Trợ lý AI**, phần **Ứng dụng khác**, với redirect URI ghi trong tài liệu của ứng dụng. Sau đó nhập client ID và mã bí mật vào ứng dụng.

Lập trình viên có thể xem máy chủ bằng
[MCP Inspector](https://github.com/modelcontextprotocol/inspector). Công cụ này
được tính là ứng dụng trên máy tính:

```sh
npx @modelcontextprotocol/inspector
```

Chọn **Add Servers → Add manually**, chọn kiểu kết nối **Streamable HTTP**, nhập
địa chỉ rồi bật kết nối.

## Bảo mật và riêng tư

- **Nội dung trợ lý đọc được sẽ rời khỏi máy chủ của bạn.** Nội dung đó gửi tới công ty cung cấp trợ lý, theo điều khoản tài khoản của người dùng ở đó. Bản ghi chuẩn chứa tên, số điện thoại, địa chỉ và mọi thứ các nguồn gửi tới. Trước khi bật, hãy kiểm tra xem điều này có đúng quy định của đơn vị và pháp luật không, và có cần dùng tài khoản doanh nghiệp của trợ lý không.
- **Mỗi người tự quyết định.** open-mdm luôn hỏi, cho thấy ứng dụng nào đang yêu cầu và với tài khoản nào, và chỉ gửi quyền tới địa chỉ đã biết của trợ lý đó.
- **Người lạ có thể gửi một liên kết xin quyền.** Chỉ bấm **Cho phép** ngay sau khi chính mình bắt đầu kết nối. Trang xin quyền cũng nhắc điều này.
- **Bản ghi có thể chứa lời điều khiển trợ lý.** Một khách hàng có thể gõ vào biểu mẫu nội dung nhằm đánh lừa trợ lý. Vì vậy trợ lý không được xuất, xoá sạch hay quản lý gì, và mọi thay đổi đều được ghi kèm tên trợ lý. Lần gộp nào sai thì tách lại được, giá trị đã sửa thì bỏ được, nhưng cặp đã để riêng hoặc đã tách sẽ không tự quay lại. Muốn chắc hơn, hãy tắt **Cho phép trợ lý thay đổi**.
- **Kết nối kết thúc** khi người dùng ngắt hoặc mất vai trò, sau 30 ngày không dùng, và sau 30 ngày kể từ lần cuối người đó đăng nhập vào open-mdm. Nhờ vậy, người đã bị gỡ khỏi dịch vụ đăng nhập cũng mất trợ lý, chậm nhất sau 30 ngày; muốn dừng ngay, đặt vai trò của họ thành "Không có quyền". Khi quản trị viên tắt một trợ lý ở trang Quản trị, mọi kết nối của trợ lý đó dừng ngay.
- **Nhật ký thao tác** cho biết ai đã kết nối trợ lý nào và mọi thay đổi do trợ lý thực hiện. Những gì trợ lý đọc thì không được ghi lại ở đó.
- **Giới hạn** là 120 lần gọi mỗi phút cho mỗi người.

## Khi gặp lỗi

| Bạn thấy gì | Cách xử lý |
| --- | --- |
| Claude: "Couldn't reach the MCP server" | Chạy lệnh `curl` [ở trên](#máy-chủ-cần-có) từ ngoài mạng của bạn. Thường là tường lửa hoặc lớp chống bot chặn yêu cầu, hoặc địa chỉ thiếu đuôi `/mcp` |
| Claude: "Authorization with the MCP server failed" | Địa chỉ trong Claude phải đúng như ở trang **Trợ lý AI**. Nếu bạn đã đổi tên miền, hãy gỡ kết nối rồi thêm lại, vì Claude không cho sửa |
| "ở đây đang tắt trợ lý AI" hoặc "trợ lý này đang bị tắt ở đây" | Quản trị viên bật ở trang **Quản trị** |
| "chúng tôi không biết ứng dụng đã mở trang này" | Ứng dụng không có trong danh sách. Quản trị viên thêm ở phần **Ứng dụng khác**. Nhật ký chạy của open-mdm có dòng `assistant refused` kèm redirect URI |
| Gemini: không có **+ Custom** | Google chưa mở cho tài khoản này. Tài khoản công ty hay trường học không có tính năng này |
| Gemini: "Access is not provisioned for this application" | Cùng lý do như trên |
| Gemini: đăng nhập xong nhưng không thấy kết nối | Quay lại trang Gemini và chọn **Connect** lần thứ hai |
| Gemini: "Session token is expired" | Làm lại từ đầu và hoàn tất trong 15 phút |
| ChatGPT: thiếu công cụ mới, hoặc vẫn hiện công cụ cũ | Mở plugin và chọn **Refresh** |
| "This connection may only read" | Ngắt kết nối ở trang **Trợ lý AI**, kết nối lại và đánh dấu **Cho phép cả thay đổi**. Lựa chọn này chỉ có với người duyệt và quản trị viên, và chỉ khi trang Quản trị cho phép thay đổi |
| Trợ lý không dùng tới open-mdm | Bật Open MDM trong cuộc trò chuyện. Với Claude dùng **+ → Connectors**, với ChatGPT và Gemini gõ `@`. Nhắc tên Open MDM trong câu hỏi cũng giúp trợ lý hiểu |
| Trước đây dùng được, nay bị yêu cầu đăng nhập | Kết nối đã bị gỡ, 30 ngày không dùng, hoặc đã 30 ngày bạn không đăng nhập vào open-mdm. Hãy đăng nhập vào đó rồi kết nối lại |

Nhật ký chạy của open-mdm có một dòng cho mỗi yêu cầu bị từ chối, kèm lý do:
`docker logs open-mdm | grep "assistant refused"`.

## Thông tin cho lập trình viên

| | |
| --- | --- |
| Kiểu kết nối | Streamable HTTP tại `/mcp`, không dùng phiên |
| Protected resource | `/.well-known/oauth-protected-resource/mcp` (RFC 9728) |
| Authorization server | `/.well-known/oauth-authorization-server` (RFC 8414). Luồng mã với PKCE (`S256`), `resource` (RFC 8707) và `iss` (RFC 9207) |
| Client | Client ID metadata document, đăng ký động tại `/oauth/register`, hoặc ứng dụng do quản trị viên thêm |
| Scope | `mdm.read`, `mdm.write` |
| Token | Access token có hạn 1 giờ, refresh token có hạn 30 ngày. Refresh token đổi sau mỗi lần dùng, trừ Gemini và ứng dụng có mã bí mật. `/oauth/revoke` kết thúc kết nối |

Các trợ lý được nhận ra chỉ qua redirect URI, vì ứng dụng nào cũng có thể tự nhận
bất kỳ tên và client ID nào:

| Trợ lý | Redirect URI |
| --- | --- |
| Claude | `https://claude.ai/api/mcp/auth_callback`, và địa chỉ tương tự trên `claude.com` |
| ChatGPT | `https://chatgpt.com/connector_platform_oauth_redirect`, `https://chatgpt.com/connector/oauth/…` |
| Gemini | `https://oauth-redirect.googleusercontent.com/r/user_bound_…` và các biến thể, cùng hai địa chỉ của Antigravity |
| Ứng dụng trên máy tính | `http://localhost`, `http://127.0.0.1` hoặc `http://[::1]` với cổng và đường dẫn bất kỳ |

Nếu một hãng đổi địa chỉ, hãy thêm địa chỉ mới ở phần **Ứng dụng khác** trong lúc
chờ bản cập nhật, hoặc sửa danh sách trong [oauth.go](../../internal/oauth/oauth.go).

| Công cụ | Vai trò | Có thay đổi dữ liệu |
| --- | --- | --- |
| `get_my_profile`, `list_domains`, `search`, `fetch`, `list_records`, `lookup_record`, `list_duplicates`, `get_quality`, `get_reference_data` | Người xem | |
| `list_jobs`, `list_refused_rows` | Người duyệt | |
| `decide_duplicate`, `split_record`, `correct_value`, `remove_correction`, `map_codes` | Người duyệt | Có |
| `list_audit_log` | Quản trị viên | |

Các công cụ nằm trong [tools.go](../../internal/api/tools.go). Hệ thống không làm
việc thay cho một người cụ thể, ví dụ tác vụ chạy hằng đêm, nên dùng khoá API và
[API HTTP](integration.md).
