// Vietnamese for texts the server writes: errors, reasons, states and audit
// entries. The server speaks English only, because its texts also reach
// programs and the database. A text that is missing here is shown in English.
import { models } from './api'
import { labelOf, lang } from './i18n'

const exact: Record<string, string> = {
  // Errors
  'sign in first': 'hãy đăng nhập trước',
  'you do not have access to this': 'bạn không có quyền làm việc này',
  'not found': 'không tìm thấy',
  'internal error': 'máy chủ gặp lỗi',
  'the file is empty': 'tệp trống',
  'the file is not UTF-8; in Excel, save it as "CSV UTF-8"': 'tệp không phải UTF-8; trong Excel, hãy lưu dạng "CSV UTF-8"',
  'the form has no file': 'chưa chọn tệp',
  'give a source, the id column and at least one mapped column': 'cần có nguồn, cột mã và ít nhất một cột được ghép với thuộc tính',
  'url must be an http or https address without a password': 'địa chỉ phải là http hoặc https và không chứa mật khẩu',
  'there are no records to load': 'không có bản ghi nào để nạp',
  'a code list needs a name and a label': 'danh mục cần có tên và nhãn',
  'a key needs a name': 'khoá cần có tên',
  'a pair in these groups was kept apart earlier': 'trước đó đã có người quyết định để riêng một cặp trong hai nhóm này',
  'the records are already merged; split one instead': 'hai bản ghi đã được gộp; hãy tách một bản ghi ra',
  'the golden record has only this source': 'bản ghi chuẩn chỉ còn một nguồn này',
  'the value is empty': 'giá trị trống',
  'training needs at least 500 records': 'cần ít nhất 500 bản ghi để huấn luyện',
  'suggestions work with the weighted method; train the statistical one again instead':
    'đề xuất chỉ dùng cho phương pháp trọng số; với phương pháp thống kê, hãy huấn luyện lại',
  'AI assistants are turned off here': 'ở đây đang tắt trợ lý AI',
  'this assistant is turned off here': 'trợ lý này đang bị tắt ở đây',
  'we do not know the app that opened this page, so it gets no access': 'chúng tôi không biết ứng dụng đã mở trang này, nên không cấp quyền cho nó',
  'the request of the app is not complete': 'yêu cầu của ứng dụng bị thiếu thông tin',
  'an app needs a name': 'ứng dụng cần có tên',
  'the redirect URI must be an https address': 'redirect URI phải là địa chỉ https',
  'source and source_id are required, up to 200 characters': 'cần có source và source_id, tối đa 200 ký tự',
  'a model needs a name (lowercase letters, digits, _), a label and attributes':
    'mô hình cần có tên (chữ thường, chữ số, _), nhãn và thuộc tính',
  'matching: thresholds must be above 0': 'các ngưỡng điểm phải lớn hơn 0',
  'matching: review_threshold must not exceed auto_threshold': 'điểm chuyển cho người duyệt không được cao hơn điểm tự gộp',
  'matching: auto_min_weight is more than all rules together': 'trọng số cần có để tự gộp lớn hơn tổng trọng số của mọi quy tắc',
  'matching: the statistical method needs trained parameters': 'phương pháp thống kê cần được huấn luyện trước',

  // Why a value is not used
  'code has no mapping': 'mã chưa được ánh xạ',
  'not an email address': 'không phải địa chỉ email',
  'not a phone number': 'không phải số điện thoại',
  'not a date such as 2026-01-31': 'không phải ngày dạng 2026-01-31',
  'does not have the expected form': 'không đúng dạng quy định',
  'not an allowed value': 'không nằm trong các giá trị cho phép',

  // Notes on match quality
  'No better rules were found. The current ones agree with people as well as any tried.':
    'Không tìm được quy tắc tốt hơn. Quy tắc hiện tại đã khớp với quyết định của người duyệt ngang mọi phương án đã thử.',

  // Job states and names
  queued: 'đang chờ',
  running: 'đang chạy',
  done: 'xong',
  failed: 'thất bại',
  Upgrade: 'Nâng cấp',

  // Why a golden record changed
  created: 'tạo mới',
  'matched automatically': 'tự động gộp',
  'matched again with new rules': 'so khớp lại theo quy tắc mới',
  'merged by a steward': 'người duyệt gộp',
  'split by a steward': 'người duyệt tách',

  // Audit log
  system: 'hệ thống',
  load: 'nạp bản ghi',
  'start load': 'bắt đầu nạp',
  merge: 'gộp',
  'keep apart': 'để riêng',
  split: 'tách',
  'correct value': 'sửa giá trị',
  'remove correction': 'bỏ giá trị đã sửa',
  'delete source record': 'xoá bản ghi nguồn',
  erase: 'xoá sạch',
  export: 'xuất dữ liệu',
  'change model': 'đổi mô hình',
  'change code list': 'đổi danh mục mã',
  'draw quality sample': 'lấy mẫu đo chất lượng',
  'add webhook': 'thêm webhook',
  'change webhook': 'đổi webhook',
  'delete webhook': 'xoá webhook',
  'change role': 'đổi vai trò',
  'create key': 'tạo khoá',
  'revoke key': 'thu hồi khoá',
  'change assistants': 'đổi cài đặt trợ lý AI',
  'add app': 'thêm ứng dụng',
  'delete app': 'xoá ứng dụng',
  'connect assistant': 'kết nối trợ lý AI',
  'disconnect assistant': 'ngắt kết nối trợ lý AI',
  assistant: 'trợ lý',
  assistants: 'các trợ lý',
  changes: 'được thay đổi',
  setup: 'được thiết lập tích hợp',
  app: 'ứng dụng',
  records: 'số bản ghi',
  sources: 'nguồn',
  'source records': 'bản ghi nguồn',
  'source record': 'bản ghi nguồn',
  'new golden id': 'mã bản ghi chuẩn mới',
  attribute: 'thuộc tính',
  version: 'phiên bản',
  list: 'danh mục',
  job: 'tác vụ',
  active: 'đang bật',
  user: 'người dùng',
  role: 'vai trò',
  key: 'khoá',
  source: 'nguồn',
  pairs: 'số cặp',
}

const label = (english: string) => {
  const a = models.value.flatMap((m) => m.attributes).find((a) => a.label === english)
  return a ? labelOf(a) : english
}

const patterns: [RegExp, (...parts: string[]) => string][] = [
  [/^(?:invalid|conflict): (.+)$/s, (rest) => say(rest)],
  [/^record (\d+): (.+)$/s, (n, rest) => `bản ghi ${n}: ${say(rest)}`],
  [/^line (\d+) of the file: (.+)$/s, (n, rest) => `dòng ${n} của tệp: ${say(rest)}`],
  [/^the model changed during the load: (\S+): (.+)$/s, (id, rest) => `mô hình đã đổi trong lúc nạp: ${id}: ${say(rest)}`],
  [/^the request is larger than (\d+) MB$/, (n) => `yêu cầu lớn hơn ${n} MB`],
  [/^the file is larger than (\d+) MB; split it$/, (n) => `tệp lớn hơn ${n} MB; hãy chia nhỏ`],
  [/^two columns are called (.+)$/, (name) => `có hai cột cùng tên ${name}`],
  [/^the file has no column (.+)$/, (name) => `tệp không có cột ${name}`],
  [/^unknown attribute (.+)$/, (name) => `không có thuộc tính ${name}`],
  [/^attribute (".+") is required$/, (name) => `thiếu thuộc tính bắt buộc ${name}`],
  [/^attribute (".+") is not valid text$/, (name) => `thuộc tính ${name} chứa ký tự không hợp lệ`],
  [/^attribute (".*"): needs a unique lowercase name and a label$/, (name) => `thuộc tính ${name}: cần tên viết thường không trùng và một nhãn`],
  [/^link (".*"): needs a unique lowercase name, a label and a target domain$/, (name) => `liên kết ${name}: cần tên viết thường không trùng, nhãn và miền đích`],
  [/^rule (".*"): weight must be positive$/, (name) => `trọng số của ${name} phải lớn hơn 0`],
  [/^the model is at version (\d+) now; reload it first$/, (n) => `mô hình đã lên phiên bản ${n}; hãy tải lại trang trước`],
  [/^pair was already decided \((\w+)\)$/, (s) => `cặp này đã có người quyết định: ${s === 'merged' ? 'gộp' : 'để riêng'}`],
  [/^code (".*") is empty or listed twice$/, (code) => `mã ${code} trống hoặc bị lặp`],
  [/^mapping (.*) is incomplete, repeated or points to an unknown code$/, (m) => `ánh xạ ${m} còn thiếu, bị lặp hoặc trỏ tới mã không tồn tại`],
  [
    /^suggestions need at least (\d+) decided pairs, with 10 of each answer; there are (\d+) same and (\d+) different$/,
    (n, same, different) => `cần ít nhất ${n} cặp đã quyết định, mỗi loại từ 10 cặp; hiện có ${same} cặp là một và ${different} cặp khác nhau`,
  ],
  [
    /^Only (\d+) labelled pairs; label at least (\d+) before trusting this comparison\.$/,
    (n, want) => `Mới có ${n} cặp được gán nhãn; hãy gán ít nhất ${want} cặp rồi mới tin vào so sánh này.`,
  ],
  [/^unknown assistant (".*")$/, (name) => `không có trợ lý ${name}`],
  [/^(.+) \(through (.+)\)$/, (name, app) => `${name} (qua ${app === 'an app on a computer' ? 'ứng dụng trên máy tính' : app})`],
  [/^longer than (\d+) characters$/, (n) => `dài hơn ${n} ký tự`],
  [/^the receiver answered (.+)$/, (status) => `bên nhận trả lời ${status}`],
  [/^source (.+) updated$/, (s) => `nguồn ${s} cập nhật`],
  [/^source (.+) deleted$/, (s) => `xoá nguồn ${s}`],
  [/^(.+) corrected by a steward$/, (a) => `người duyệt sửa ${label(a)}`],
  [/^correction of (.+) removed$/, (a) => `bỏ giá trị đã sửa của ${label(a)}`],
  [/^Model version (\d+)$/, (n) => `Mô hình phiên bản ${n}`],
  [/^Code list (.+)$/, (name) => `Danh mục mã ${name}`],
]

export function say(text: string): string {
  if (lang.value !== 'vi') return text
  if (Object.hasOwn(exact, text)) return exact[text]!
  for (const [pattern, translate] of patterns) {
    const m = pattern.exec(text)
    if (m) return translate(...m.slice(1))
  }
  return text
}
