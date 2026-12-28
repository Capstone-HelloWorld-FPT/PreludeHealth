# Đặc tả backend PreludeHealth

Bản này nói backend phải làm gì để đúng SRS-V3 (ProHabRAG, bản 27/12/2026 cả nhóm đã duyệt).
Mã `BR-…` và `QC-…` là mã quy tắc trong SRS. Khi bản này và SRS khác nhau thì SRS đúng, và phải sửa bản này.

Bản này chỉ tóm tắt. Trước khi làm một việc phải đọc nguyên văn các quy tắc của việc đó và bảng quyền 3.2 trong SRS: file "SRS-V3.docx", bản có mã `BR-107-15` và `QC-47`. Các bản xuất trước đó đã cũ, dù có bản cũng ghi "Sửa lần cuối: 27/12/2026".

| File | Dùng để |
|---|---|
| `spec.md` | Hành vi, bảng dữ liệu, API của từng việc |
| `rules.tsv` | Từng quy tắc SRS thuộc việc nào, đã làm chưa, test nào kiểm |
| `tasks.md` | Danh sách việc, thứ tự, trạng thái |
| `adr.md` | Các quyết định thiết kế và lý do |
| `../port/contract/` | Hợp đồng API: đường dẫn, dữ liệu gửi và nhận, mã lỗi, ai gọi được |

Đường dẫn và dữ liệu của API chỉ ghi ở hợp đồng API, không lặp lại ở đây. Hợp đồng là bản nháp tới khi frontend và mobile đã đọc; cách sửa ở `../port/README.md`. Tên bảng là tên đang có trên `main`; bảng hoặc cột chưa có được ghi "cần thêm".

## 1. Phạm vi

**Làm:** 15 luồng vận hành phòng khám: CAP-60, 61, 62, 63, 64, 65, 66, 70.1, 70.2, 77, 78, 104, 105, 106, 107, phần backend của quy tắc chung (mục 5 SRS), và các việc đã hứa trong điều khoản (mục 10).

**Không làm:** CAP-67 (hỏi đáp AI), CAP-68 (nạp tài liệu), CAP-69 (cập nhật khi tài liệu đổi). Backend chỉ cung cấp phần giao tiếp, xem mục 8. Nhánh `guideline-library` là bản thử nghiệm, không phải nguồn cho bản này.

**Ngoài MVP theo SRS:** thu phí, hóa đơn, thanh toán bảo hiểm, nghiên cứu, kết nối trực tiếp với phần mềm bệnh án.

## 2. Quy tắc áp dụng cho mọi API

1. **Kiểm quyền ở máy chủ, hai lớp.** Lớp 1: vai trò có quyền đó không. Lớp 2: người này có đang phụ trách đúng người bệnh này không (ADR-05). Bị chặn trên dữ liệu người bệnh thì ghi `ACCESS_DENIED`.
2. **Nhật ký đi cùng thao tác.** Ghi trong cùng transaction; ghi lỗi thì thao tác bị hủy. Chỉ các việc cấp cứu ở QC-25 được làm trước, ghi bù sau (ADR-04).
3. **Không ghi đè dữ liệu chuyên môn.** Sửa là thêm phiên bản mới, giữ bản cũ (ADR-07).
4. **Thiếu con số cấu hình thì khóa chức năng dùng số đó** và trả tên số còn thiếu. Chỉ các lựa chọn ghi "Mặc định" ở phụ lục A chạy ngay khi chưa ai lưu (ADR-12).
5. **Việc nhiều phần thì xong hết hoặc không đổi gì** (QC-31). Gửi lại cùng một yêu cầu không tạo hai bản: client gửi `client_key`. Với PUT thì không cần khóa: gửi lại đúng nội dung cũ nhận kết quả như lần đầu, không ghi thêm phiên bản, nhật ký hay thông báo; `409` chỉ khi nội dung khác hoặc sai trạng thái (ADR-15).
6. **Hai mốc giờ:** giờ xảy ra thật và giờ máy chủ nhận. Mốc 24 giờ, giai đoạn và thứ tự lần khám tính theo giờ xảy ra (QC-32).
7. **Nhật ký, SMS, thông báo đẩy, email không chứa** mật khẩu, OTP, tên bệnh, bài tập, kết quả khám.
8. **Mã lỗi:** `401` chưa đăng nhập, `403` không có quyền, `404` không có hoặc không được biết là có, `409` sai trạng thái hoặc thiếu cấu hình, `422` dữ liệu sai. Lỗi `409` luôn kèm `code` để giao diện hiện đúng lý do.
9. **Không ai dùng quyền nhân viên trên hồ sơ của chính mình.** Không tự làm bác sĩ chính, bác sĩ khám thay, bác sĩ nhận cảnh báo hay KTV của mình; danh sách chọn người cũng không hiện chính họ. Việc Trưởng khoa phải duyệt cho hồ sơ của chính mình thì người duyệt thứ hai làm. Ngoại lệ: phòng khám chỉ có 1 lễ tân thì lễ tân tự sửa được phần hành chính của mình, nhật ký ghi "tự sửa". Kiểm ở lớp 2 (ADR-13).
10. **Hạn tính theo một cách chung** ở BE-44: ngày làm việc, ngày liên tục, hạn luật định, hạn theo giờ. Các việc khác gọi hàm chung, không tự cộng ngày.

## 3. Trạng thái

Tên dùng trong code là chữ thường có gạch dưới. Chuyển trạng thái ngoài bảng thì trả `409`.

| Đối tượng | Trạng thái và chuyển |
|---|---|
| Hồ sơ người bệnh | `pending_consent` → `active` (mục đích 1 Có) hoặc `restricted` (Không); `active` ↔ `restricted`; `emergency_temp` → gộp vào hồ sơ thật, hoặc đóng khi quá hạn chờ danh tính. Cờ đi kèm: `is_pending_id`, `is_pending_capacity`. Trạng thái hồ sơ không bao giờ chặn việc khám. |
| Đợt điều trị | `active` → `pending_close` → `closing` → `closed`; `active` → `closing` khi được đóng thẳng; `pending_close` → `active` khi người bệnh quay lại, đổi ý, chấp hành lại, hoặc Trưởng khoa từ chối đóng; `closing` → `active` chỉ khi báo mất nhầm. `closed` không mở lại. |
| Phiên bản lộ trình | `draft` → `approved`, `rejected`, `outdated`; `approved` → lưu trữ khi có bản mới. "Cần xem lại" và "tạm dừng" là mốc trên bản `approved` (`needs_review_at`, `paused_at`). |
| Buổi tập | `booked` → `checked_in` → `recorded` hoặc `not_done`; `booked` → `missed` hoặc `cancelled`. |
| Liên kết người nhà | `pending` → `active`, `rejected`, `expired`; `active` → `revoked`, `expired`. Liên kết lại cần mã mời mới. |
| Cảnh báo | `new` → `in_progress` → `closed`; quá hạn nhận hoặc quá hạn ghi kết quả → `overdue` → `in_progress`. |
| Ca làm | nháp → `confirmed`. Chỉ ca `confirmed` được dùng để chọn người và đặt lịch. |

Code hiện tại còn nhiều chỗ trái SRS. Các chỗ đã tìm thấy là các dòng `conflict` và `partial` trong `rules.tsv`, kèm lý do. Việc nào chạm tới bảng đó thì sửa trong việc đó. Hai chỗ không có mã `BR`, `QC` nên ghi ở đây:

- `SUPER_ADMINS` cho email trong danh sách mọi quyền, trừ các quyền về người bệnh (BE-04 đã chặn theo bảng 3.2, CS-06). Danh sách này vẫn dựa vào email nên sẽ hỏng khi bỏ đăng nhập bằng email ở BE-09.
- `DocumentStatus` đang là `draft/processing/published/retired`; SRS mục 4.5 dùng bộ khác. Thuộc phần AI.

## 4. Nền tảng (BE-02 đến BE-05)

### BE-02 Nhật ký và gửi lại an toàn
Bảng: `access_logs`, `queued_access_logs`, `client_requests`. Code: `services/audit.rs`, `services/client_requests.rs`.
- `audit::Entry` ghi: ai, vai trò, thay ai (`acting_for_id`), hành động, người bệnh, đợt, đối tượng, kết quả, giờ xảy ra. Chỉ ghi tên trường đã đổi, không ghi giá trị.
- `record()` gọi trong cùng `db::transaction` với thao tác; ghi lỗi thì thao tác bị hủy. Lượt bị từ chối (`denied()`) thì ghi trước khi mở transaction.
- `record_urgent()` chỉ dùng cho việc cấp cứu ở QC-25: hiện hướng dẫn 113; tạo, gửi, chuyển cấp cảnh báo; khóa bài; tạm dừng lộ trình vì nghi đột quỵ mới; tạo hồ sơ `emergency_temp`. Nhật ký lỗi thì sự kiện vào hàng chờ kèm giờ thật, mỗi phút ghi bù một lần.
- Cơ sở dữ liệu chặn sửa, xóa `access_logs`.
- `client_requests::once()`: cùng `client_key` gửi lần hai thì trả kết quả lần đầu, không chạy lại. Chỉ trả về mã (id), không trả dữ liệu người bệnh, vì kết quả được lưu lại.
- Nhật ký lỗi hiện mới ghi ra log máy chủ. Gửi thông báo cho Quản trị làm ở BE-33, sau khi có vai trò (BE-04).
- API phân quyền cũ đã được sửa để thay đổi và nhật ký của nó nằm cùng transaction.

### BE-03 Cấu hình có phiên bản
Bảng: `clinic_settings`.
- Danh sách khóa cấu hình cố định trong code, lấy từ mục 7.1 SRS (phụ lục A). Khóa lạ bị từ chối.
- Mỗi khóa thuộc một trong ba loại (ADR-12):
  - **Phải nhập:** để trống, không có gợi ý, chưa nhập thì khóa chức năng. Ví dụ ngưỡng huyết áp, mạch và giới hạn số đợt của từng bác sĩ.
  - **Gợi ý:** API trả số điền sẵn, chỉ có hiệu lực sau khi lưu.
  - **Mặc định:** chạy ngay với giá trị mặc định, người có quyền đổi được. Gồm ba lựa chọn của Trưởng khoa (BR-106-17) và các số kỹ thuật do Quản trị lưu (sai mật khẩu, phiên đăng nhập).
- Kiểm số trước khi lưu: giới hạn của bác sĩ là số nguyên từ 0; các số đếm từ 1; mức giảm Barthel từ 5 đến 100, chia hết cho 5; huyết áp tâm thu cao hơn tâm trương. Giảm giới hạn xuống dưới số đang phụ trách thì người bệnh cũ giữ nguyên.
- Đổi ba lựa chọn của Trưởng khoa chỉ áp dụng cho việc làm sau đó, trừ bài thận trọng ở nhà (BE-23).
- Mỗi lần đổi là phiên bản mới kèm người đổi, lý do. Áp dụng từ lúc lưu.
- Chức năng cần số chưa có: trả `409`, `code: setting_missing`, kèm tên khóa.
- Trưởng khoa sửa số chuyên môn, Quản trị sửa số kỹ thuật và giờ mở cửa. Lễ tân, bác sĩ thường, KTV không sửa được.

### BE-04 Vai trò, Trưởng khoa, ủy quyền
Bảng: `roles`, `permission_nodes`, `doctors.is_department_head`, `head_delegations`.
- Vai trò: lễ tân, bác sĩ, KTV, Curator, quản trị, người bệnh, người nhà. "Bác sĩ chính", "bác sĩ khám thay", "bác sĩ trực" là quan hệ với người bệnh, không phải vai trò. "Trưởng khoa" là cờ trên đúng 1 tài khoản bác sĩ cơ hữu, đúng phạm vi, hành nghề từ 36 tháng.
- Ủy quyền Trưởng khoa: 1 bác sĩ đúng phạm vi, hành nghề từ 36 tháng, 1 người mỗi lúc, có từ ngày, đến ngày, ảnh văn bản. Trong hạn thì làm được mọi việc của Trưởng khoa, nhật ký ghi "thay Trưởng khoa". Hết hạn hoặc bị hủy thì tắt ngay.
- Vắng từ 90 ngày mà chưa có văn bản chấp thuận: không bật ủy quyền. Hệ thống nhắc theo mốc 15, 90, 180 ngày.
- Không có ai được ủy quyền: việc cần Trưởng khoa bị khóa, trừ cảnh báo cấp cứu.
- Người duyệt thứ hai: dùng khi người duyệt cũng là bác sĩ chính của ca, là chính người bệnh đó, hoặc bị khiếu nại. Chỉ thấy đúng ca đó. Không có ai đủ điều kiện thì được tự duyệt, bắt buộc có lý do.
- Quản trị không đọc được bệnh án.
- Một tài khoản có thể có phần Làm việc và phần Cá nhân (là người bệnh, người nhà, người đại diện). Mỗi phiên ở một phần; quyền nhân viên chỉ có hiệu lực ở phần Làm việc (ADR-13).

### BE-05 Mã hóa, mật khẩu, file
Bảng: `stored_files`, các cột `*_enc`.
- Mật khẩu băm bằng Argon2id hoặc PBKDF2-HMAC-SHA-256, mỗi tài khoản một salt. Mật khẩu bcrypt cũ được băm lại khi đăng nhập đúng. `laravel-rust` 0.1.4 chỉ có bcrypt, nên phải thêm một crate băm mật khẩu.
- Số giấy tờ và số BHYT mã hóa ở từng ô bằng AES-256-GCM. `laravel-rust` 0.1.4 có sẵn, chọn bằng `APP_CIPHER`; mặc định đang là AES-256-CBC. Tìm trùng qua bản băm có khóa, không giải mã cả bảng.
- File mã hóa khi lưu. Đường dẫn mở file có hạn (tạm 5 phút), kiểm quyền trước khi cấp.
- Mỗi khóa một việc. Khóa không nằm trong mã nguồn, nhật ký, email.

## 5. Thiết lập, tài khoản, đăng ký (BE-06 đến BE-16)

### BE-06 Thông tin phòng khám, danh mục kỹ thuật, dấu hiệu dừng tập
Bảng: `clinic_settings`, `techniques`, `technique_conditions`, `technique_prerequisites`, `symptom_rules`.
- Phòng khám: giấy phép, phạm vi, giờ mở cửa, điện thoại, điện thoại trực, danh sách bệnh viện gần. Số cấp cứu luôn là 113.
- Trưởng khoa duyệt danh mục kỹ thuật và bảng chống chỉ định. Kỹ thuật chưa duyệt không dùng được trong lộ trình.
- Bảng phân mức dấu hiệu: Chỉ ghi nhận, Cần chú ý, Khẩn cấp; dùng chung cho chatbot, tập tại nhà, buổi tập. E1 đến E6 cố định ở mức Khẩn cấp, không hạ được. Chưa duyệt bảng thì khóa chức năng dùng bảng.
- Bảng có thêm ngưỡng huyết áp, mạch trước tập; hệ thống không tự điền và không gợi ý số nào.

### BE-07 Nhân sự
Bảng: `doctors`, `therapists`, `therapist_skills`, `practice_registrations`, `practice_hours`.
- Chỉ Quản trị tạo, khóa, mở khóa tài khoản nhân viên. Khóa thì phần Làm việc dừng ngay ở mọi máy, dữ liệu cũ giữ nguyên. Phần Cá nhân không bị ảnh hưởng.
- Mỗi nhân viên có số điện thoại riêng, không dùng chung. Quản trị đổi số sau khi kiểm giấy tờ. Email không bắt buộc.
- Họ tên nhân viên hiện trong ứng dụng lấy từ hồ sơ nhân sự do Quản trị nhập.
- Mỗi bác sĩ, KTV có giấy phép, phạm vi, loại (cơ hữu, cộng tác), giờ hành nghề, nơi làm khác. Chưa hoàn tất đăng ký hành nghề: không xếp ca, không gán được.
- Giờ ở phòng khám trùng giờ nơi khác: chặn lưu.
- Đổi giờ hoặc phạm vi: phiên bản đăng ký mới. Nhắc hạn báo Sở Y tế (10 ngày khi thêm người, 3 ngày làm việc khi nghỉ), xuất được danh sách.

### BE-08 Ca làm và khung giờ
Bảng: `work_shifts`; cần thêm bảng giờ rảnh của bác sĩ cộng tác nếu trạng thái nháp của `work_shifts` không đủ.
- Chỉ Trưởng khoa tạo, sửa, chốt ca. Ca theo buổi sáng, chiều, nằm trong giờ mở cửa và giờ đã đăng ký hành nghề.
- Bác sĩ cộng tác gửi giờ rảnh trước; ca của họ phải nằm trong giờ rảnh và họ tự xác nhận không trùng nơi khác.
- Ca chưa chốt không hiện ở bất kỳ API chọn người hay đặt lịch nào. Buổi phòng khám nghỉ thì không chốt được ca (BE-44).
- Ca chốt chia thành khung (tạm 30 phút), mỗi khung có sức chứa (tạm 1). Khung đủ người thì không đặt thêm được, kể cả khi hai lễ tân đặt cùng lúc.

### BE-09 Kích hoạt, đăng nhập, quên mật khẩu
Bảng: `accounts`, `verification_codes`, `refresh_tokens`, `terms`, `consents`.
- Mọi tài khoản đăng nhập bằng số điện thoại, kể cả nhân viên. Một số là một tài khoản.
- Một tài khoản có thể vừa là người bệnh, vừa là người nhà hoặc người đại diện của người khác: số đã có tài khoản thì liên kết vào tài khoản đó (BR-60-02, BR-60-14).
- Tài khoản nhân viên đang chỉ có email: Quản trị nhập số điện thoại trước khi bỏ đăng nhập bằng email.
- Người bệnh và nhân viên không tự đăng ký. Chỉ người nhà tự đăng ký, và phải có mã mời (BE-37). Bỏ đăng nhập Google (ADR-09). Frontend phải đổi cùng lúc.
- Đường dẫn kích hoạt gửi tới số đã đăng ký, dùng 1 lần, hạn 24 giờ. Lễ tân gửi lại cho người bệnh, Quản trị gửi lại cho nhân viên. Đặt mật khẩu xong thì người dùng tự đăng nhập.
- Người bệnh, người đại diện, người nhà phải đồng ý điều khoản khi kích hoạt; nhân viên thì không, trừ lần đầu mở phần Cá nhân. Đồng ý điều khoản không bật mục đích dữ liệu nào.
- OTP: 5 phút, sai tối đa 3 lần. OTP và đường dẫn lưu dạng băm. Nhân viên đặt lại mật khẩu bằng đường dẫn do Quản trị gửi, không nhận OTP. Người bệnh sai OTP quá số lần hoặc không nhận được tin thì ra quầy.
- Đặt lại mật khẩu, đổi mật khẩu hoặc bị khóa tài khoản thì mọi phiên dừng ngay ở lần gọi API kế tiếp, không chờ token hết hạn.
- Sai mật khẩu 5 lần liền: khóa đăng nhập 15 phút rồi tự mở; muốn vào sớm hơn thì đặt lại mật khẩu. Chỉ chặn đăng nhập mới: người đang đăng nhập vẫn dùng tiếp và vẫn nhận cảnh báo. Quản trị đổi được hai số này.
- Sai số điện thoại hay sai mật khẩu đều trả cùng một câu. Câu trả lời khi bị khóa cũng không được để lộ số nào có tài khoản.
- Phần Làm việc: phiên tối đa 12 giờ. Phần Cá nhân: 30 ngày. Cả hai tính từ lúc đăng nhập, làm mới phiên không kéo dài thêm. Tài khoản có cả hai phần thì mỗi phần theo hạn của nó.
- Hết phiên hoặc đang khóa màn hình thì cảnh báo vẫn tới điện thoại bác sĩ, không có tên hay triệu chứng.
- Quên mật khẩu: tài khoản còn phần Làm việc thì theo cách của nhân viên, đã nghỉ việc thì theo cách của người bệnh.
- Máy nhân viên không thao tác 15 phút thì khóa màn hình. Giao diện che màn hình và giữ chữ đang gõ; backend trả `403`, `code: session_locked` cho phiên đó tới khi nhập lại đúng mật khẩu; làm mới phiên không mở khóa. Lần gọi tự động có header `X-Background: true` và lần làm mới phiên không tính là thao tác. Giờ thao tác cuối ở `refresh_tokens.last_active_at`.
- API phiên: tạo, xóa, làm mới là ba thao tác trên `/api/auth/session` (ADR-14).
- Đổi số điện thoại của người bệnh: chỉ lễ tân làm, sau khi kiểm giấy tờ.
- Nhật ký giữ ít nhất 12 tháng, gồm cả đăng nhập sai, tạm khóa, khóa và mở tài khoản, và vai trò đang dùng.

### BE-10 Hồ sơ hành chính người bệnh
Bảng: `patients`, `patient_profile_versions`.
- Phải tìm trước khi tạo: theo số điện thoại, giấy tờ, hoặc họ tên và ngày sinh. Tạo mới khi có hồ sơ có thể trùng thì trả `409` kèm danh sách để đối chiếu.
- Bắt buộc: họ tên, ngày sinh, số điện thoại, lý do đến khám. Thiếu số giấy tờ vẫn tạo được, bật `is_pending_id`.
- Khóa giấy tờ gồm loại, số, và quốc tịch nếu là hộ chiếu; mỗi khóa thuộc đúng 1 hồ sơ. Số điện thoại liên lạc được trùng.
- Bổ sung số giấy tờ mà trùng hồ sơ cũ: gộp vào hồ sơ cũ.
- Lễ tân chỉ đọc và sửa phần hành chính; API không trả dữ liệu chuyên môn cho lễ tân.
- Mỗi lần sửa là một phiên bản, nhật ký ghi tên trường đã đổi, không ghi giá trị.
- Hồ sơ là bản đúng duy nhất của họ tên, ngày sinh, giới tính; chỉ lễ tân sửa. Ứng dụng chỉ hiển thị, nên `PATCH /api/profile` chỉ còn cho người nhà sửa tên của chính mình. Người bệnh báo sai ở quầy hoặc gửi yêu cầu trong ứng dụng (BE-48).

### BE-11 Hồ sơ cấp cứu
Bảng: `emergency_records`, `patients`.
- Tạo được khi chưa có họ tên, giấy tờ, số điện thoại. Không tài khoản, không SMS, không gán bác sĩ, không buổi tập, không tái khám.
- Vẫn tạo được khi nhật ký lỗi.
- Biết danh tính: gộp vào hồ sơ thật. Quá hạn chờ (tạm 1 tháng): đóng, không xóa.
- Từ chối chuyển viện: lưu bản cam kết đã ký.

### BE-12 Năm mục đích đồng ý
Bảng: `terms`, `consents`.
- Mục đích: 1 tài khoản, 2 hỏi đáp AI, 3 chia sẻ người nhà, 5 AI đề xuất bài, 6 video. Số 4 bỏ trống. Mỗi mục chọn riêng; không trả lời là Không.
- Mỗi lựa chọn là một dòng mới: người ký, phiên bản điều khoản, cách ký, lễ tân hỗ trợ, thời gian. Không sửa, không xóa.
- Ký tay hoặc OTP về số của chính người ký. Số dùng chung thì không nhận OTP.
- Mục 1 quyết định `active` hay `restricted`. Rút có hiệu lực ngay. Rút mục 1 hoặc 3 thì kết thúc liên kết người nhà.
- Lưu bệnh án là thông báo, không phải lựa chọn.
- Hỏi tại quầy lúc đăng ký. Người ký không có mặt thì xác nhận bằng OTP. Có tài khoản rồi thì người bệnh bật, tắt mục 2 đến 6 trong ứng dụng.

### BE-13 Khả năng tự quyết và người đại diện
Bảng: `capacity_assessments`, `representatives`.
- Lễ tân chỉ gắn cờ cần đánh giá. Bác sĩ chính hoặc bác sĩ khám thay trong lượt đó ghi Có hoặc Không kèm lý do.
- Dưới 18 tuổi: không tự đồng ý. Tròn 18 tuổi thì nhắc đánh giá lại.
- Tối đa 1 người đại diện đang hiệu lực. Đổi người cần giấy tờ đúng loại, kết thúc người cũ và bật người mới trong một bước.
- Loại đại diện: người bệnh chọn, gia đình chọn, theo pháp luật hoặc ủy quyền, tổ chức chăm sóc, người tự nguyện giúp. Người tự nguyện giúp không được quyết việc điều trị.
- Người ký tạm và người đại diện do người bệnh hoặc gia đình chọn chỉ quyết việc điều trị. Họ không được đồng ý mục đích nào, kể cả mục 1: cả 5 mục để tắt, hồ sơ giữ `pending_consent`, vẫn khám và điều trị. Lựa chọn người bệnh đã tự làm trước đó thì giữ nguyên. Tổ chức chăm sóc cũng vậy, trừ khi là người giám hộ theo pháp luật.
- Không có ai quyết: Trưởng khoa quyết từng việc, ghi lý do.

### BE-14 Tài khoản người bệnh và người đại diện
- Chỉ tạo khi hồ sơ `active` và không còn `is_pending_id`. Số đã là tên đăng nhập của người bệnh khác thì phải nhập số khác.
- Người không có tài khoản vẫn được khám, tập, đặt lịch như thường.
- Người đại diện do người bệnh hoặc gia đình chọn chỉ có tài khoản khi hồ sơ đang `active` nhờ người bệnh đã tự đồng ý mục 1 từ trước. Người ký tạm không có tài khoản. Khi không có, phòng khám trao đổi tại quầy, qua điện thoại hoặc giấy.
- Số dùng chung đã là tên đăng nhập của người khác thì người bệnh có ba cách: đưa số khác; liên kết người giữ số làm người nhà (người bệnh ký tay, không dùng OTP); hoặc không có tài khoản.
- Số của người đại diện đã có tài khoản thì liên kết, chưa có thì tạo.

### BE-15 Gán bác sĩ chính và mở đợt
Bảng: `assignments`, `treatment_episodes`, `assignment_requests`.
- Danh sách chọn: có phạm vi PHCN, tài khoản hoạt động, đang trong ca đã chốt, số đợt dưới giới hạn. Bác sĩ cơ hữu xếp trước; bác sĩ cộng tác cũng chọn được.
- Gán lần đầu mở luôn đợt `active`, cùng một transaction.
- Giới hạn tính các đợt `active`, `pending_close`, `closing`. Hai lễ tân gán cùng lúc không được làm vượt giới hạn.
- Trưởng khoa đặt giới hạn cho từng bác sĩ (`doctors.max_patients`). Để trống thì không gán được bác sĩ đó; 0 là không nhận người bệnh mới.
- Không còn ai: vào danh sách chờ có thứ tự và hạn, báo Trưởng khoa.

### BE-16 Đổi bác sĩ chính
- Lễ tân tạo yêu cầu kèm lý do, Trưởng khoa duyệt hoặc từ chối có lý do. Trưởng khoa là bác sĩ cũ thì người duyệt thứ hai duyệt.
- Phải có bàn giao trước khi đổi. Đổi trong một bước, không hở, không chồng. Bác sĩ cũ mất quyền ngay; việc đang chờ chuyển sang bác sĩ mới.

## 6. Khám và lộ trình (BE-17 đến BE-26)

### BE-17 Quyền xem và mở màn khám
- Mở màn khám: chỉ bác sĩ chính, bác sĩ khám thay trong lượt đó, KTV có phân công (KTV lượng giá chỉ xem chẩn đoán, chỉ định và nhập điểm).
- Trưởng khoa xem được hồ sơ mọi người bệnh, chỉ xem; không thấy bản nháp, video, chat riêng. Mỗi lần xem ghi `ACCESS_GRANTED` trước khi trả dữ liệu; ghi lỗi thì không trả.
- Bỏ cờ Trưởng khoa thì mất quyền ngay ở lần gọi sau.

### BE-18 Lần khám
Bảng: `visits`, `clinical_records`, `clinical_findings`, `conditions`, `treatment_goals`.
- Bắt buộc: ngày giờ khởi phát (có cờ ước tính), thể đột quỵ, bên liệt, giai đoạn lâm sàng, trả lời "nghi đột quỵ mới". Chọn "không phải đột quỵ" thì các trường đột quỵ không bắt buộc, và không lập được lộ trình.
- Mỗi mục vận động, chống chỉ định: Có, Không, Chưa rõ, kèm vùng cơ thể và ngày. Để trống là Chưa rõ.
- Giai đoạn thời gian tính từ giờ khởi phát: dưới 24 giờ siêu cấp; tới 3 tháng hồi phục sớm; tới 6 tháng hồi phục muộn; sau đó mạn tính. Đúng mốc thì tính giai đoạn sau. Không tính từ điểm NIHSS, mRS, Barthel như ghi chú trong code hiện tại.
- Giai đoạn lâm sàng (liệt mềm, liệt cứng, hòa nhập): bác sĩ chính nhập là `confirmed`, bác sĩ khám thay nhập là `proposed`. Ghi đè phải có lý do.
- Dải điểm: Barthel 0–100, NIHSS 0–42, mRS 0–6, FIM 18–126.
- Lưu là phiên bản mới. Giai đoạn đổi thì lộ trình "cần xem lại"; `proposed` thì chưa.
- Mục tiêu: việc cần làm được, cách đo, ngày xem lại, mong muốn của người bệnh.

### BE-19 Chỉ định lượng giá và chấm điểm
Bảng: `therapy_orders`, `conditions`, `assignments`.
- KTV chỉ chấm khi đã có chẩn đoán và chỉ định lượng giá. Bác sĩ tự chấm được.
- Phân công lượng giá không cho tập, không cho gửi đề nghị, không tính vào giới hạn 1 KTV mỗi kỹ năng, tự kết thúc khi lưu điểm.

### BE-20 Đột quỵ cấp và đủ điều kiện ngoại trú
- Khởi phát dưới 24 giờ hoặc nghi đột quỵ mới: lưu lần khám trước, rồi báo đỏ, chặn lập lộ trình, tạm dừng lộ trình đang chạy.
- Bác sĩ chính ghi "đủ điều kiện ngoại trú: Có, Không" kèm lý do, bệnh nền, thuốc đang dùng, giấy ra viện. Chưa ghi hoặc Không thì chặn lập lộ trình.
- Trưởng khoa chọn giấy ra viện có bắt buộc không (`discharge_paper_required`, mặc định không). Bắt buộc mà thiếu thì không lưu được "Có"; không bắt buộc mà thiếu thì ghi lý do.

### BE-21 Xếp nhóm bài tập
Bảng: `techniques`, `technique_conditions`, `clinical_findings`.
- Hàm thuần: nhận hồ sơ khám mới nhất và bảng điều kiện đã duyệt, trả mỗi bài đúng 1 nhóm, xét theo thứ tự: Bị khóa, Chưa tới lúc, Thiếu dữ liệu, Thận trọng, Phù hợp.
- Bài không Phù hợp luôn kèm lý do, dữ liệu gây ra lý do và số quy trình.
- Chưa rõ thì vào Thiếu dữ liệu, không đoán là Phù hợp.
- Chống chỉ định theo vùng chỉ khóa bài tập vùng đó. ST-09, ST-10, ST-11 là các ca kiểm bắt buộc.
- Tài liệu không ghi chống chỉ định thì trả "tài liệu không ghi", không trả "an toàn".

### BE-22 Tạo bản nháp lộ trình
Bảng: `roadmap_versions`, `roadmap_items`.
- Chỉ bác sĩ chính, trên đợt `active`. Thiếu điều kiện thì trả danh sách mục thiếu.
- Gọi AI chỉ khi mục đích 5 là Có. Gói gửi đi được dựng từ danh sách trường cho phép, không có định danh hay ghi chú tự do.
- Kết quả AI được kiểm lại: bài nằm trong nhóm Phù hợp, trích dẫn khớp. Mục không đạt bị bỏ và liệt kê cho bác sĩ.
- Lập thủ công dùng được khi không có AI; bài vẫn qua xếp nhóm, gắn nhãn "Doctor-Added".
- Thứ tự theo quan hệ "phải có trước". KTV, người bệnh, người nhà, Trưởng khoa không thấy bản nháp.

### BE-23 Duyệt lộ trình
- Chỉ bác sĩ chính. Lúc duyệt, máy chủ xếp nhóm lại từng bài theo hồ sơ mới nhất và kiểm nguồn lần cuối.
- Không duyệt được khi: còn bài Bị khóa, Chưa tới lúc hoặc Thiếu dữ liệu; bài Thận trọng thiếu lý do hoặc cách giữ an toàn; bài thiếu liều; bài tập ở nhà thiếu ngày tập hoặc số lần; nguồn hết hiệu lực hoặc tạm ngưng.
- Bài Thận trọng tắt sẵn, bật được kèm ghi chú. "Tập ở nhà" mặc định tắt.
- Bài Thận trọng tập ở nhà (BR-106-17): Trưởng khoa chọn có cho phép không (`caution_exercises_at_home`, mặc định không). Khi cho phép, bác sĩ chính vẫn phải bật từng bài và ghi lý do, ai hỗ trợ ở nhà, khi nào phải dừng. Thiếu thì chưa duyệt được. Tắt lựa chọn này thì các bài đó ẩn khỏi màn hình tập tại nhà ngay, báo bác sĩ chính và người bệnh.
- Bài chống chỉ định luôn khóa, không có cấu hình nào mở được. Chỉ mở khi khám lại thấy không còn chống chỉ định.
- Nguồn đổi trạng thái: bản nháp trích nguồn đó thành `outdated`, tạo nháp mới, chép phần bác sĩ đã sửa còn hợp lệ.
- Từ chối phải có lý do. Nháp chờ quá 2 ngày làm việc thì nhắc, lần 2 báo Trưởng khoa.

### BE-24 Đồng ý điều trị
Bảng: `treatment_consents`.
- Trước buổi tập đầu của lộ trình: người giải thích, người quyết, Đồng ý hoặc Từ chối, phiên bản, cách ký. Chưa có thì không tập được ở phòng khám lẫn ở nhà.
- Bản mới thêm kỹ thuật hoặc rủi ro thì hỏi lại. Chỉ giảm liều, bỏ bài, đổi thứ tự thì không.

### BE-25 Cập nhật khi thể trạng đổi
Bảng: `exercise_locks`, `roadmap_versions`.
- Bài đang tập thành chống chỉ định hoặc Chưa tới lúc: khóa ngay ở phòng khám và ở nhà, không chờ bản mới. Bỏ bản nháp mới thì bài vẫn khóa.
- Nghi đột quỵ mới: tạm dừng cả lộ trình. Chỉ mở lại khi bác sĩ chính khám lại, bỏ cờ và xác nhận đủ điều kiện ngoại trú.
- Điểm xấu đi theo ngưỡng: chỉ gợi ý tạm dừng, bác sĩ quyết và ghi lý do.
- Bản nháp cũ thành `outdated`. Bản nháp mới hiện khác biệt so với bản đang chạy.

### BE-26 Đề nghị của KTV
Bảng: `proposals`.
- Hai loại: đổi giai đoạn lâm sàng, chỉnh lộ trình đã duyệt. Tối đa 1 đề nghị đang chờ cho mỗi loại.
- Người gửi phải đang được phân công trị liệu. Bằng chứng đổi giai đoạn không quá 14 ngày.
- Chỉ bác sĩ chính quyết. Đồng ý đổi giai đoạn tạo phiên bản khám mới; đồng ý chỉnh lộ trình tạo bản nháp mới. Đổi bác sĩ thì đề nghị chuyển theo.

## 7. Tập, lịch, theo dõi, đóng đợt (BE-27 đến BE-38, BE-40 đến BE-43)

### BE-27 Chỉ định trị liệu và xếp KTV
Bảng: `therapy_orders`, `assignments`, `assignment_requests`.
- Chỉ bác sĩ chính ra chỉ định, trên đợt `active`, có lộ trình đã duyệt.
- Trưởng khoa chọn ai xếp KTV (`therapist_assigned_by`): lễ tân (mặc định) hoặc bác sĩ chính. Khi là bác sĩ chính thì lễ tân chỉ xem lịch và gọi báo người bệnh. Người xếp chỉ chọn được KTV đúng kỹ năng, có ca đã chốt, còn khung trống. Mỗi kỹ năng 1 KTV phụ trách. Không có ai thì vào danh sách chờ, báo bác sĩ chính.
- Đổi KTV trong một bước, có bàn giao. Tập thay chỉ có quyền trong buổi đó.

### BE-28 Tái khám và khám thay
Bảng: `visits`.
- Có ca đã chốt thì đặt khung giờ (`FOLLOWUP_BOOKED`). Chưa có thì lưu tuần dự kiến (`FOLLOWUP_PLANNED`); chốt ca tuần đó thì nhắc lễ tân xếp giờ.
- Đổi ca không tự hủy lịch: trả danh sách lịch bị ảnh hưởng và người khám thay phù hợp.
- Người bệnh chọn giữ ngày với bác sĩ khám thay, hoặc dời trong khoảng cho phép. Không trả lời là giữ ngày.
- Bác sĩ khám thay chỉ có quyền trong lần khám đó, không tính vào giới hạn.
- Người không dùng ứng dụng, hồ sơ `restricted`, hoặc đổi dưới 24 giờ: tạo việc gọi điện cho lễ tân.

### BE-29 Đổi và hủy lịch
Bảng: `visits`, `therapy_sessions`.
- Người bệnh tự đổi, hủy khi còn từ 24 giờ. Người nhà có G1 chỉ xem.
- Hủy thì trả khung, không tính là vắng, không mở lại. Hủy đủ N buổi liền thì báo bác sĩ chính. Buổi hủy vì sự cố phòng khám không tính.
- Không có khung phù hợp thì giữ lịch cũ và vào danh sách chờ.

### BE-30 Buổi tập tại phòng khám
Bảng: `therapy_sessions`, `exercise_sessions`, `symptom_reports`.
- Chưa có lộ trình đã duyệt hoặc chưa đồng ý điều trị: buổi chỉ đánh giá.
- KTV chỉ mở được buổi mình phụ trách hoặc tập thay; thấy phần kỹ năng của mình, bài bị khóa, chống chỉ định đang có, kết quả tập ở nhà.
- Trước tập: huyết áp, mạch, dấu hiệu; so với ngưỡng đã duyệt, ngưỡng riêng của người bệnh chỉ được chặt hơn. Trưởng khoa chưa đặt ngưỡng: chỉ mở được buổi chỉ đánh giá. Cần chú ý hoặc ngoài ngưỡng: không tập. Khẩn cấp: tạo cảnh báo, hướng dẫn 113; đã chuyển viện thì tự gắn nhãn "Đang nằm viện" (BE-34).
- Kết quả từng bài: đủ, một phần, không tập kèm lý do. Sửa là phiên bản mới.
- Hết buổi không điểm danh: `missed`, trừ buổi đã hủy, người bệnh nằm viện, phòng khám đang mất kết nối.

### BE-31 Phiếu sự cố
Bảng: `incident_reports`.
- Tách khỏi hồ sơ; chỉ người lập và Trưởng khoa xem. Mức NC0 đến NC3. NC2, NC3 báo Trưởng khoa ngay. Nhắc hạn 60 ngày ghi cách phòng ngừa.

### BE-32 Tập tại nhà
Bảng: `roadmap_items`, `exercise_sessions`, `stored_files`.
- Chỉ trả bài đã duyệt, được phép tập ở nhà, đúng ngày, không bị khóa, đã có đồng ý điều trị và có địa chỉ nơi tập.
- Đánh dấu phải có xác nhận; lưu người nhập, giờ thật, giờ nhận. Bài đã dừng mà đánh dấu gửi muộn: vẫn lưu, báo bác sĩ chính.
- Video cần mục đích 6, tối đa 2 phút và 100 MB; chỉ người bệnh, bác sĩ chính, KTV phụ trách, người nhà có G2 xem; mỗi lần xem ghi nhật ký; xóa file khi đóng đợt.
- Bỏ tập: 3 ngày phải tập liên tiếp báo KTV; dưới 50% trong 7 ngày báo bác sĩ chính (cần ít nhất 3 ngày phải tập). Không bao giờ báo người nhà.
- API trang chủ trả một trong bốn tình trạng: chưa có lộ trình, có lộ trình, tạm dừng, đợt đã đóng.

### BE-33 Cảnh báo
Bảng: `alerts`, `symptom_reports`, `exercise_locks`, `contact_attempts`.
- Mức theo bảng đã duyệt, không dùng AI. Khẩn cấp và Cần chú ý: khóa bài còn lại, tạo cảnh báo. Đang có cảnh báo mở thì gộp vào, nặng hơn thì nâng mức.
- Gửi bác sĩ chính; ngoài ca thì thêm một bác sĩ trực. Không có bác sĩ chính: Trưởng khoa giao một bác sĩ đang trong ca. Ngoài giờ mở cửa: hạn tính từ lúc mở cửa. Có hạn nhận và hạn ghi kết quả riêng từng mức; quá hạn báo Trưởng khoa, vắng thì báo mọi bác sĩ trong ca.
- Bác sĩ đang giữ cảnh báo xem được hồ sơ người bệnh đó tới khi cảnh báo đóng hoặc chuyển.
- Chỉ bác sĩ chính mở khóa. Khẩn cấp không phải báo nhầm: phải khám trực tiếp trước. Còn chống chỉ định thì không mở được.
- Không liên lạc được chưa phải kết quả cuối; cảnh báo vẫn mở. Người nhà đã liên kết nhận "có báo cấp cứu", không kèm thông tin bệnh.
- Hệ thống không tự gọi 113.

### BE-34 Đang nằm viện và người bệnh đã mất
- Nhãn "Đang nằm viện" trên đợt `active`: hủy buổi đã xếp, khóa bài, không đếm vắng, không nhắc. Gỡ khi bác sĩ chính khám lại. Quá 30 ngày thì bác sĩ phải quyết.
- Đã mất: ngừng ngay mọi tin nhắc, hủy buổi, báo bác sĩ chính. Sau khi bác sĩ xác nhận: đóng đợt, khóa tài khoản, kết thúc liên kết người nhà. Báo nhầm thì khôi phục được.

### BE-35 Vắng buổi và mất liên lạc
Bảng: `contact_attempts`, `episode_closures`.
- Vắng N buổi liền: báo lễ tân, bác sĩ chính. Lễ tân ghi ít nhất 3 lần gọi trong 7 ngày, khác ngày và khác khung giờ.
- Bác sĩ chính xem xét trong 2 ngày làm việc: liên lạc thêm, chờ đóng, hoặc báo Trưởng khoa. Người dễ tổn thương thì Trưởng khoa xem trước.
- Chờ đóng: gửi thông báo, chờ 21 ngày, hủy buổi đã xếp. Người bệnh quay lại thì về `active`; vắng quá M ngày phải lượng giá lại.
- Hết hạn hệ thống không tự đóng: bác sĩ chính đề nghị, Trưởng khoa duyệt.

### BE-36 Đóng đợt
Bảng: `episode_closures`, `discharge_checklists`, `visits`.
- Chỉ bác sĩ chính đóng, bắt buộc 1 trong 8 lý do. Hoàn thành, chuyển tuyến, đã mất, ngoài phạm vi, thay đổi tình trạng: đóng thẳng. Mất liên lạc, xin dừng chưa ký, bác sĩ ngừng điều trị: Trưởng khoa duyệt.
- Xin dừng đã ký thì đóng ngay. OTP gửi về số của chính người ký được coi là đã ký, trừ số dùng chung. Chưa ký thì sau 14 ngày Trưởng khoa duyệt đóng với nhãn "chưa ký", không ghi như đã ký. Bác sĩ ngừng điều trị: báo trước ít nhất 14 ngày.
- Danh mục kiểm chỉ cho lý do Hoàn thành; thiếu mục thì ghi lý do. `closed` khi bác sĩ ký tóm tắt.
- Đợt sau: tiếp nối khi đóng vì mất liên lạc hoặc xin dừng chưa quá 90 ngày, còn lại là đợt mới. "Thay đổi tình trạng" đóng và mở trong một bước.
- Sau khi đóng đợt, phân công còn tới mốc muộn nhất: 90 ngày, hết hạn theo dõi tại nhà, xong hẹn tái khám. Kết thúc ngay nếu lý do đóng là chuyển tuyến, bác sĩ ngừng điều trị, ngoài phạm vi, đã mất.
- Tập tại nhà sau khi đóng: chỉ khi hoàn thành hoặc xin dừng và bác sĩ cho tập tiếp; có ngày kết thúc, tối đa 6 tháng; không video.
- Người bệnh đã mất: theo BE-34, rồi đóng thẳng, không cần cam kết, danh mục kiểm hay tái khám.
- Trưởng khoa cũng là bác sĩ chính của ca: người duyệt thứ hai duyệt (chọn sẵn ở BE-04).
- Đóng đợt thì phát sự kiện để xóa video và để phần AI xóa chat (CS-09).
- Xuất file phiếu khám, phiếu buổi tập, tóm tắt để đưa vào bệnh án gốc.

### BE-37 Liên kết người nhà
Bảng: `caregiver_links`.
- Người kiểm soát là người bệnh tự quyết được, hoặc người đại diện theo pháp luật. Người ký tạm và người đại diện do gia đình chọn không được mời hay duyệt.
- Người nhà chưa có tài khoản thì đăng ký bằng số điện thoại, OTP và mã mời, đồng ý điều khoản; không có mã thì không đăng ký được. Cần mục đích 3 và hồ sơ không `restricted`. Mã dùng 1 lần, hạn 48 giờ. Liên kết `pending` quá hạn thì `expired`.

### BE-38 Quyền người nhà và quyền xem của người bệnh
Bảng: `caregiver_permissions`, `access_logs`.
- Năm nhóm: G1 lịch, G2 lộ trình và bài, G3 tiến triển, G4 hồ sơ và tóm tắt, G5 hỏi AI. Đổi quyền là phiên bản mới, có hiệu lực từ lần gọi sau.
- Mỗi lần gọi kiểm: liên kết `active`, nhóm được cấp, mục đích 3 còn, không `restricted`. Ghi nhật ký trước khi trả.
- Không bao giờ trả cho người nhà: chat riêng, số giấy tờ, bản nháp.
- Liên kết tự kết thúc khi hết ngày, rút mục đích 3, `restricted`, đã mất.
- Người bệnh xem được "ai đã xem dữ liệu của tôi" và hồ sơ của mình, trừ bản nháp, bàn giao, phiếu sự cố.
- Người nhà có G2 đánh dấu bài thay và xem video được; lưu đúng người nhập.
- Rút đồng ý video: nhân viên không mở được nữa. Xóa video chỉ xóa file.

### BE-40 Sự cố và nhập bù
Bảng: `outages`, `backfill_entries`.
- Nhập bù lưu giờ xảy ra và giờ nhập; quyền xét theo giờ xảy ra. Có bản mới hơn thì giữ cả hai, bác sĩ chính chọn. Một bên khóa thì giữ khóa.
- Máy chủ ngừng: cộng số ngày ngừng vào hạn của người bệnh; việc tự chạy bị lỡ thì chạy bù 1 lần; tin nhắc đã quá giờ thì không gửi.
- Trưởng khoa đối chiếu số tờ giấy với số mục đã nhập, đủ mới đóng sự cố.

### BE-41 Gói dự phòng
- Cuối ngày và trước giờ mở cửa tạo 2 tệp mã hóa cho ngày làm việc tới: một cho lễ tân (không có thông tin y khoa), một cho bác sĩ và KTV (mỗi người chỉ mở được phần của mình). Ghi ai tạo, ai mở.
- Sao lưu và khôi phục là việc vận hành máy chủ. Backend ghi các sự kiện sự cố của QC-35, và sau khi khôi phục liệt kê bài đang khóa, lộ trình tạm dừng, đồng ý đã rút để kiểm lại trước khi mở.

### BE-42 Cho nhân sự nghỉ
- Liệt kê người bệnh, lịch hẹn, buổi tập, đề nghị, cảnh báo đang chờ, và người đang theo dõi sau khi đóng đợt. Còn việc chưa chuyển thì chưa hoàn tất được.
- Chưa có người thay hoặc giấy phép hết hiệu lực: tạm dừng dịch vụ thuộc phạm vi của người đó.
- Hoàn tất thì tắt phần Làm việc của tài khoản, giữ hồ sơ và nhật ký. Nếu người đó cũng là người bệnh hoặc người nhà thì phần Cá nhân vẫn dùng được.

### BE-43 Thông báo trong ứng dụng và SMS
Bảng: `notifications`.
- Mọi luồng gửi qua port `notices`, không gọi thẳng nhà cung cấp SMS.
- Chỉ gửi khi transaction của người gọi đã lưu xong. Gửi SMS lỗi thì không làm hỏng thao tác chính.
- Nội dung không chứa tên bệnh, bài tập, kết quả khám. Log không ghi nội dung SMS, OTP hay đường dẫn.
- Thông báo cho người bệnh chỉ gửi khi đã đồng ý mục đích 1; luồng gọi tự kiểm điều này.
- Chưa có nhà cung cấp SMS thì tin được giữ ở "Hộp tin thử": OTP và đường dẫn hiện trên một màn hình, không ghi vào log. Chỉ dùng với dữ liệu giả, bật bằng biến `SMS_DRIVER=inbox`. Bản dùng thật còn bật thì ứng dụng từ chối khởi động; có test cho việc này. Nhãn "DEMO" và hộp tin thử đi cùng nhau.

## 8. Giao tiếp với phần AI và tài liệu (BE-39)

| Phần AI cần | Backend cung cấp |
|---|---|
| Biết người bệnh có được dùng chatbot không | API nội bộ trả: mục đích 2, mục đích 3, quyền G5 của người nhà, trạng thái hồ sơ |
| Báo dấu hiệu cấp cứu từ chatbot | API tạo cảnh báo, nguồn `chatbot`, đi chung luồng BE-33. Khách, bác sĩ, KTV hỏi thì không tạo cảnh báo |
| Biết khi nào phải xóa chat | Sự kiện: đợt đã đóng |
| Dữ liệu người bệnh cho câu hỏi của người nhà | Chỉ nhóm đã được cấp, đã bỏ định danh |

| Backend cần | Phần AI cung cấp |
|---|---|
| Bài đề xuất từ danh sách Phù hợp | Danh sách mã kỹ thuật, lời giải thích, mã mục nguồn |
| Tài liệu đổi trạng thái | Sự kiện: mã mục, trạng thái cũ, trạng thái mới. Backend khóa nháp đang trích mục đó |

Bản gốc của tài liệu nằm ở `documents`, `document_sections` trên `main`. Khi phần AI chưa có, backend chạy đủ 15 luồng với lộ trình lập thủ công.

Gọi AI qua một cổng trung gian (OpenRouter hoặc Vercel AI SDK) thì phải bật chế độ không lưu dữ liệu, không dùng để huấn luyện, và chỉ cho phép nhà cung cấp mô hình trong danh sách đã duyệt. Danh sách trống hoặc không đường nào đạt thì coi như AI lỗi, bác sĩ lập thủ công; không tự chuyển sang nhà cung cấp ngoài danh sách. Không bật tìm trên mạng của bên trung gian. Chỉ máy chủ được gọi, khóa truy cập nằm ở máy chủ, nhật ký ghi nhà cung cấp và mô hình đã xử lý. Chỉ gửi nội dung đã lọc theo BE-22 (QC-44).

## 9. Còn chờ

Không chặn việc viết code, nhưng phải xong trước khi dùng dữ liệu thật.

| Điểm | Đang làm theo |
|---|---|
| Nhà cung cấp SMS | Hộp tin thử (BE-43) |
| Máy chủ đặt tại Việt Nam | Chưa đưa dữ liệu thật lên |
| Danh sách nhà cung cấp mô hình AI được duyệt | Danh sách trống, không gọi AI |
| Luật sư chưa kiểm OTP có đủ là cam kết bằng văn bản không (BR-66-11) | Nhận OTP, trừ số dùng chung. Nếu không đủ thì chỉ nhận ký tay |
| Trả lời của Ban Cơ yếu về mật mã dân sự (QC-41) | Coi như phải nộp hồ sơ |
| Ai tạo tài khoản Quản trị đầu tiên | Lệnh chạy trên máy chủ (ADR-09) |
| Trả lời khiếu nại và báo trước khi đổi điều khoản có số tạm nhưng SRS không ghi ai lưu | Quản trị |

## 10. Lịch nghỉ, điều khoản và quyền dữ liệu (BE-44 đến BE-49)

`rules.tsv` chỉ theo dõi mã `BR` và `QC`. Mã `DK` (điều khoản) và `CS` (chính sách) phần lớn dẫn lại các quy tắc đó nên không theo dõi riêng. Về thời hạn lưu (CS-09): bệnh án 10 năm, người đã mất 30 năm; backend không có chức năng xóa bệnh án, bằng chứng đồng ý hay nhật ký xem.

### BE-44 Lịch nghỉ và cách tính hạn
Bảng: `clinic_closures`.
- Quản trị nhập giờ mở cửa hằng tuần và ngày nghỉ, cả ngày hoặc một buổi. Nhắc nhập lịch năm sau trước 30 ngày. Hai loại: ngày lễ theo luật và ngày phòng khám tự nghỉ.
- Một hàm chung tính mọi hạn (QC-43):

| Hạn ghi trong quy tắc | Cách tính |
|---|---|
| "ngày làm việc", "giờ mở cửa" | Bỏ qua lúc phòng khám nghỉ. Ngày đầu được đếm là ngày làm việc kế tiếp. Ngày mở nửa buổi vẫn là ngày làm việc |
| "ngày" (như 14, 21, 90) | Đếm liên tục. Ngày cuối trúng ngày nghỉ thì dời tới hết ngày làm việc kế tiếp |
| Hạn do luật đặt (yêu cầu dữ liệu, khiếu nại, báo Sở Y tế) | Chỉ bỏ qua ngày nghỉ hằng tuần và lễ theo luật, không bỏ qua ngày phòng khám tự nghỉ |
| Hạn 72 giờ, 24 giờ | Đếm liên tục theo giờ, không kéo dài |

- Thêm ngày nghỉ đè lên ca đã chốt: ca đó đóng, các lịch đã đặt vào danh sách cần dời để lễ tân gọi người bệnh. Không tìm người thay, không tự hủy (BR-105-08).
- Cảnh báo tới trong ngày nghỉ xử lý như ngoài giờ mở cửa (BE-33). Ngày tập tại nhà không đổi.

### BE-45 Điều khoản và chính sách
Bảng: `terms`, `consents`.
- Quản trị đăng phiên bản mới kèm chỗ đổi và ngày áp dụng, báo trước 15 ngày qua ứng dụng và SMS. Trong thời gian đó vẫn theo bản cũ.
- Đọc được khi chưa đăng nhập, có số phiên bản và ngày áp dụng. Giữ mọi phiên bản cũ.
- Từ ngày áp dụng, lần mở ứng dụng đầu tiên hỏi đồng ý lại. Chưa đồng ý thì API trả `403`, `code: terms_not_accepted`, trừ API điều khoản và phiên đăng nhập. Vẫn được khám và điều trị.
- Có thêm mục đích dùng dữ liệu thì hỏi riêng mục đích đó (BE-12); đồng ý điều khoản không thay cho việc này.
- Nhật ký: `TERMS_PUBLISHED`, `TERMS_ACCEPTED`.

### BE-46 Khóa tài khoản vi phạm
Bảng: `account_violations`.
- Chỉ dùng với tài khoản người bệnh, người đại diện, người nhà vi phạm DK-05, phải có bằng chứng. Quản trị thực hiện.
- Lần đầu nhắc và ghi lại, vi phạm lại mới khóa. Cố xem dữ liệu chưa được chia sẻ hoặc dùng tài khoản của người khác thì khóa ngay.
- Khóa thì mọi phiên dừng ngay; báo lý do và cách khiếu nại qua SMS hoặc giấy. Vẫn được khám, tập; đồng ý về dữ liệu và trạng thái hồ sơ không đổi. Khóa người nhà không ảnh hưởng người bệnh và ngược lại.
- Mở lại khi khiếu nại đúng hoặc người dùng cam kết không lặp lại.
- Khác với tạm khóa vì sai mật khẩu (BE-09): tạm khóa tự mở và không dừng phiên đang chạy.
- Nhật ký: `USER_ACCOUNT_LOCKED`, `USER_ACCOUNT_UNLOCKED`.

### BE-47 Khiếu nại
Bảng: `complaints`; cần thêm cột ghi khiếu nại về chính Trưởng khoa.
- Nhận trong ứng dụng, ở quầy, qua điện thoại. Người bị khóa tài khoản vẫn gửi được ở quầy và qua điện thoại.
- Báo đã nhận trong 3 ngày làm việc (luật định, không cấu hình được), trả lời trong 7 ngày làm việc kể từ ngày nhận. Chưa xong thì báo lý do và ngày mới. Quá hạn nhắc người trả lời và Quản trị.
- Việc chuyên môn do Trưởng khoa trả lời; việc hành chính, tài khoản do Quản trị; khiếu nại về chính Trưởng khoa do người duyệt thứ hai.
- Với khiếu nại chuyên môn, lễ tân và Quản trị chỉ thấy loại, hạn và trạng thái.
- Nhật ký: `COMPLAINT_RECEIVED`, `COMPLAINT_ANSWERED`.

### BE-48 Yêu cầu về dữ liệu
Bảng: `data_requests`.
- Người bệnh hoặc người đại diện theo pháp luật gửi trong ứng dụng hoặc tại quầy (lễ tân kiểm giấy tờ). Người nhà chỉ yêu cầu với dữ liệu tài khoản của mình. Người bệnh báo sai họ tên, ngày sinh cũng đi đường này.
- Phản hồi đã nhận trong 2 ngày làm việc. Hạn làm xong, tính theo ngày:

| Loại | Hạn | Khi phải nhờ bên khác | Gia hạn 1 lần, tối đa thêm |
|---|---|---|---|
| Xem, sửa, cung cấp | 10 | 15 | 10 |
| Hạn chế, phản đối | 15 | 20 | 15 |
| Xóa | 20 | 30 | 20 |

- Lễ tân sửa phần hành chính. Bác sĩ chính xử lý phần chuyên môn bằng phiên bản mới, không xóa bản cũ. Quản trị theo dõi hạn và xóa tệp, không đọc bệnh án.
- Bệnh án, bằng chứng đồng ý, nhật ký còn hạn lưu thì không xóa; báo rõ phần nào còn giữ và vì sao.
- Rút đồng ý không đi đường này: có hiệu lực ngay (BE-12). Xin bản sao bệnh án gốc làm bằng văn bản.
- Nhật ký: `DATA_REQUEST_RECEIVED`, `DATA_REQUEST_EXTENDED`, `DATA_REQUEST_ANSWERED`.

### BE-49 Lộ dữ liệu
Bảng: `data_breaches`.
- Nhân viên nào thấy cũng báo được; Quản trị và Trưởng khoa nhận tin ngay. Trưởng khoa kết luận mức độ.
- Ghi: giờ phát hiện, loại dữ liệu, số người, hậu quả, đã làm gì, đã báo ai lúc nào.
- Nhắc hạn, tính theo giờ từ lúc phát hiện: báo người bệnh 72 giờ; báo cơ quan chuyên trách 72 giờ khi có thể gây hại; báo cơ quan có thẩm quyền 24 giờ khi hệ thống bị tấn công. Báo cơ quan nhà nước làm ngoài hệ thống.
- Báo người bệnh qua ứng dụng hoặc SMS, không có thông tin y khoa.
- Giữ hồ sơ sự cố ít nhất 5 năm. Nhật ký: `DATA_BREACH_RECORDED`, `BREACH_NOTICE_SENT`.

Xóa chat AI khi đóng đợt (BR-67-19): backend phát sự kiện đóng đợt (BE-36), phần AI xóa cả câu người nhà đã hỏi về người bệnh đó trong đợt. Cảnh báo đã tạo thì giữ. API đóng đợt trả cờ để màn hình báo trước cho bác sĩ.

## Phụ lục A. Con số cấu hình

"Gợi ý" là số điền sẵn, chỉ có hiệu lực sau khi được lưu. "Trống" là phải nhập. "Mặc định" chạy ngay, không cần lưu. Dòng không ghi gì là gợi ý.

| Khóa | Gợi ý | Dùng ở |
|---|---|---|
| Giới hạn đợt của từng bác sĩ (`doctors.max_patients`), Trưởng khoa đặt | Trống. Cách ước lượng: số lượt khám mỗi tuần × số tuần giữa hai lần khám, ví dụ 20 × 4 = 80 | BE-15 |
| `missed_sessions_limit` | 3 | BE-29, BE-35 |
| `reassess_after_absent_days` | 14 | BE-35 |
| `barthel_worsening_points` | 10 (giảm từ 10 điểm trở lên) | BE-25 |
| `caregiver_link_pending_days` | Trống | BE-37 |
| `waitlist_days` | Trống | BE-15, BE-27 |
| `hours_change_report_days` (báo Sở Y tế khi chỉ đổi giờ làm) | Trống | BE-07 |
| Ngưỡng huyết áp, mạch (`symptom_rules`) | Trống, không hiện gợi ý | BE-30 |
| `contact_attempts_min`, `contact_attempts_window_days` | 3 lần, 7 ngày | BE-35 |
| `absence_review_working_days`, `closure_approval_working_days` | 2, 2 | BE-35, BE-36 |
| `close_notice_days`, `close_notice_unread_days` | 21, 10 | BE-35 |
| `stop_commitment_days`, `discontinuation_notice_days` | 14, 14 | BE-36 |
| `continuation_days` | 90 | BE-36 |
| `home_follow_months_max` | 6 | BE-36 |
| `follow_up_tolerance_days`, `follow_up_plan_alert_days` | 3, 14 | BE-28 |
| `emergency_identity_months` | 1 | BE-11 |
| `skipped_days_limit`, `adherence_percent_min` | 3 ngày, 50% | BE-32 |
| `alert_urgent_accept_minutes`, `alert_urgent_result_minutes` | 5, 30 | BE-33 |
| `alert_caution_accept_minutes` (hạn ghi kết quả là trong ngày làm việc, không phải một con số nên không có khóa) | 60 | BE-33 |
| `alert_caution_call_attempts` | 3 | BE-33 |
| `hospital_label_days` | 30 | BE-34 |
| `video_max_seconds`, `video_max_megabytes` | 120, 100 | BE-32 |
| `evidence_max_days` | 14 | BE-26 |
| `pending_reminder_working_days` | 2 | BE-23, BE-26 |
| `late_change_hours` | 24 | BE-28, BE-29 |
| `slot_minutes`, `slot_capacity` | 30, 1 | BE-08 |
| `paper_mode_after_minutes`, `backfill_urgent_hours` | 10, 1 (việc khác: hết ngày làm việc kế tiếp) | BE-40 |
| `offline_exercise_hours` (backend trả cho ứng dụng) | 24 | BE-32 |
| `therapist_assigned_by` | Mặc định `receptionist`; hoặc `main_doctor` | BE-27 |
| `caution_exercises_at_home` | Mặc định không | BE-23 |
| `discharge_paper_required` | Mặc định không | BE-20 |
| `login_failures_max`, `login_lock_minutes` (Quản trị) | Mặc định 5, 15 | BE-09 |
| `staff_session_hours`, `client_session_days` (Quản trị) | Mặc định 12, 30 | BE-09 |
| `staff_idle_minutes` (Quản trị) | Mặc định 15 | BE-09 |
| `closure_calendar_reminder_days` (Quản trị) | 30 | BE-44 |
| `terms_notice_days` (Quản trị) | 15 | BE-45 |
| `complaint_answer_working_days` (Quản trị) | Mặc định 7, vì không được chặn việc nhận khiếu nại | BE-47 |
| `file_link_minutes` (Quản trị) | Mặc định 5 | BE-05 |

Con số của phần AI, sao lưu, khóa mã hóa và diễn tập ở mục 7.1 không nằm trong bảng này vì không do API nghiệp vụ dùng.

Hạn OTP (5 phút, 3 lần), đường dẫn kích hoạt (24 giờ) và mã mời (48 giờ) là quy tắc, không phải cấu hình của phòng khám.
