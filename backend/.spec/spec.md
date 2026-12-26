# Đặc tả backend PreludeHealth

Bản này nói backend phải làm gì để đúng SRS-V3 (ProHabRAG, bản 27/12/2026 cả nhóm đã duyệt).
Mã `BR-…` và `QC-…` là mã quy tắc trong SRS. Khi bản này và SRS khác nhau thì SRS đúng, và phải sửa bản này.

Bản này chỉ tóm tắt. Trước khi làm một việc phải đọc nguyên văn các quy tắc của việc đó và bảng quyền 3.2 trong SRS: file "SRS-V3.docx", dòng đầu ghi "Sửa lần cuối: 27/12/2026". Bản xuất ngày 24/12 đã cũ, có chỗ trái với bản này (bài chống chỉ định).

| File | Dùng để |
|---|---|
| `spec.md` | Hành vi, bảng dữ liệu, API của từng việc |
| `rules.tsv` | Từng quy tắc SRS thuộc việc nào, đã làm chưa, test nào kiểm |
| `tasks.md` | Danh sách việc, thứ tự, trạng thái |
| `adr.md` | Các quyết định thiết kế và lý do |

Đường dẫn API trong bản này là đề xuất, chốt khi làm từng việc. Tên bảng là tên đang có trên `main`; bảng hoặc cột chưa có được ghi "cần thêm".

## 1. Phạm vi

**Làm:** 15 luồng vận hành phòng khám: CAP-60, 61, 62, 63, 64, 65, 66, 70.1, 70.2, 77, 78, 104, 105, 106, 107, và phần backend của quy tắc chung (mục 5 SRS).

**Không làm:** CAP-67 (hỏi đáp AI), CAP-68 (nạp tài liệu), CAP-69 (cập nhật khi tài liệu đổi). Backend chỉ cung cấp phần giao tiếp, xem mục 8. Nhánh `guideline-library` là bản thử nghiệm, không phải nguồn cho bản này.

**Ngoài MVP theo SRS:** thu phí, hóa đơn, thanh toán bảo hiểm, nghiên cứu, kết nối trực tiếp với phần mềm bệnh án.

## 2. Quy tắc áp dụng cho mọi API

1. **Kiểm quyền ở máy chủ, hai lớp.** Lớp 1: vai trò có quyền đó không. Lớp 2: người này có đang phụ trách đúng người bệnh này không (ADR-05). Bị chặn trên dữ liệu người bệnh thì ghi `ACCESS_DENIED`.
2. **Nhật ký đi cùng thao tác.** Ghi trong cùng transaction; ghi lỗi thì thao tác bị hủy. Chỉ các việc cấp cứu ở QC-25 được làm trước, ghi bù sau (ADR-04).
3. **Không ghi đè dữ liệu chuyên môn.** Sửa là thêm phiên bản mới, giữ bản cũ (ADR-07).
4. **Thiếu con số cấu hình thì khóa chức năng dùng số đó** và trả tên số còn thiếu. Không tự điền (ADR-06).
5. **Việc nhiều phần thì xong hết hoặc không đổi gì** (QC-31). Gửi lại cùng một yêu cầu không tạo hai bản: client gửi `client_key`.
6. **Hai mốc giờ:** giờ xảy ra thật và giờ máy chủ nhận. Mốc 24 giờ, giai đoạn và thứ tự lần khám tính theo giờ xảy ra (QC-32).
7. **Nhật ký, SMS, thông báo đẩy, email không chứa** mật khẩu, OTP, tên bệnh, bài tập, kết quả khám.
8. **Mã lỗi:** `401` chưa đăng nhập, `403` không có quyền, `404` không có hoặc không được biết là có, `409` sai trạng thái hoặc thiếu cấu hình, `422` dữ liệu sai. Lỗi `409` luôn kèm `code` để giao diện hiện đúng lý do.

## 3. Trạng thái

Tên dùng trong code là chữ thường có gạch dưới. Chuyển trạng thái ngoài bảng thì trả `409`.

| Đối tượng | Trạng thái và chuyển |
|---|---|
| Hồ sơ người bệnh | `pending_consent` → `active` (mục đích 1 Có) hoặc `restricted` (Không); `active` ↔ `restricted`; `emergency_temp` → gộp vào hồ sơ thật, hoặc đóng khi quá hạn chờ danh tính. Cờ đi kèm: `is_pending_id`, `is_pending_capacity`. Trạng thái hồ sơ không bao giờ chặn việc khám. |
| Đợt điều trị | `active` → `pending_close` → `closing` → `closed`; `active` → `closing` khi được đóng thẳng; `pending_close` → `active` khi người bệnh quay lại; `closing` → `active` chỉ khi báo mất nhầm. `closed` không mở lại. |
| Phiên bản lộ trình | `draft` → `approved`, `rejected`, `outdated`; `approved` → lưu trữ khi có bản mới. "Cần xem lại" và "tạm dừng" là mốc trên bản `approved` (`needs_review_at`, `paused_at`). |
| Buổi tập | `booked` → `checked_in` → `recorded` hoặc `not_done`; `booked` → `missed` hoặc `cancelled`. |
| Liên kết người nhà | `pending` → `active`, `rejected`, `expired`; `active` → `revoked`, `expired`. Liên kết lại cần mã mời mới. |
| Cảnh báo | `new` → `in_progress` → `closed`; quá hạn nhận hoặc quá hạn ghi kết quả → `overdue` → `in_progress`. |
| Ca làm | nháp → `confirmed`. Chỉ ca `confirmed` được dùng để chọn người và đặt lịch. |

Code hiện tại còn dùng bộ tên khác: hồ sơ (`draft/active/archived`), đợt (`admitted/discharged/cancelled`), phiên bản lộ trình (thiếu `outdated`), liên kết người nhà (`pending/active/ended`). Việc nào chạm tới bảng đó thì đổi tên trong việc đó.

## 4. Nền tảng (BE-02 đến BE-05)

### BE-02 Nhật ký và gửi lại an toàn
Bảng: `access_logs`; cần thêm bảng giữ sự kiện chờ ghi bù.
- Một hàm ghi nhật ký dùng chung: ai, vai trò, thay ai (`acting_for_id`), hành động, người bệnh, đợt, đối tượng, kết quả, giờ xảy ra. Model `AccessLog` cần thêm các cột mà migration 27/12 đã tạo.
- Chỉ thêm, không sửa, không xóa. Có ràng buộc ở cơ sở dữ liệu để chặn sửa và xóa.
- Việc cấp cứu theo QC-25: hiện hướng dẫn 113; tạo, gửi, chuyển cấp cảnh báo; khóa bài; tạm dừng lộ trình vì nghi đột quỵ mới; tạo hồ sơ `emergency_temp`. Các việc này vẫn lưu khi ghi nhật ký lỗi, sự kiện được giữ lại kèm giờ thật và ghi bù.
- Nhật ký lỗi thì báo Quản trị, tin báo không có thông tin người bệnh.
- Cùng `client_key` gửi lần hai: trả kết quả lần đầu.

### BE-03 Cấu hình có phiên bản
Bảng: `clinic_settings`. API: `GET /settings`, `PUT /settings/{key}`.
- Danh sách khóa cấu hình cố định trong code, lấy từ mục 7.1 SRS (phụ lục A). Khóa lạ bị từ chối.
- Số có giá trị tạm: API trả giá trị gợi ý, nhưng chưa có hiệu lực tới khi Trưởng khoa lưu. Số chưa chốt: để trống.
- Mỗi lần đổi là phiên bản mới kèm người đổi, lý do. Áp dụng từ lúc lưu.
- Chức năng cần số chưa có: trả `409`, `code: setting_missing`, kèm tên khóa.
- Trưởng khoa sửa số chuyên môn, Quản trị sửa số kỹ thuật và giờ mở cửa. Lễ tân, bác sĩ thường, KTV không sửa được.

### BE-04 Vai trò, Trưởng khoa, ủy quyền
Bảng: `roles`, `permission_nodes`, `doctors.is_department_head`, `head_delegations`.
- Vai trò: lễ tân, bác sĩ, KTV, Curator, quản trị, người bệnh, người nhà. "Bác sĩ chính", "bác sĩ khám thay", "bác sĩ trực" là quan hệ với người bệnh, không phải vai trò. "Trưởng khoa" là cờ trên đúng 1 tài khoản bác sĩ cơ hữu, đúng phạm vi, hành nghề từ 36 tháng.
- Ủy quyền Trưởng khoa: 1 người mỗi lúc, có từ ngày, đến ngày, ảnh văn bản. Trong hạn thì làm được mọi việc của Trưởng khoa, nhật ký ghi "thay Trưởng khoa". Hết hạn hoặc bị hủy thì tắt ngay.
- Vắng từ 90 ngày mà chưa có văn bản chấp thuận: không bật ủy quyền. Hệ thống nhắc theo mốc 15, 90, 180 ngày.
- Không có ai được ủy quyền: việc cần Trưởng khoa bị khóa, trừ cảnh báo cấp cứu.
- Người duyệt thứ hai: dùng khi người duyệt cũng là bác sĩ chính của ca. Chỉ thấy đúng ca đó. Không có ai đủ điều kiện thì được tự duyệt, bắt buộc có lý do.
- Quản trị không đọc được bệnh án.

### BE-05 Mã hóa, mật khẩu, file
Bảng: `stored_files`, các cột `*_enc`.
- Mật khẩu băm bằng Argon2id hoặc PBKDF2-HMAC-SHA-256, mỗi tài khoản một salt. Mật khẩu bcrypt cũ được băm lại khi đăng nhập đúng. `laravel-rust` 0.1.4 chỉ có bcrypt, nên phải thêm một crate băm mật khẩu.
- Số giấy tờ và số BHYT mã hóa ở từng ô bằng AES-256-GCM. `laravel-rust` 0.1.4 có sẵn, chọn bằng `APP_CIPHER`; mặc định đang là AES-256-CBC. Tìm trùng qua bản băm có khóa, không giải mã cả bảng.
- File mã hóa khi lưu. Đường dẫn mở file có hạn (tạm 5 phút), kiểm quyền trước khi cấp.
- Mỗi khóa một việc. Khóa không nằm trong mã nguồn, nhật ký, email.

## 5. Thiết lập, tài khoản, đăng ký (BE-06 đến BE-16)

### BE-06 Thông tin phòng khám, danh mục kỹ thuật, dấu hiệu dừng tập
Bảng: `clinic_settings`, `techniques`, `technique_conditions`, `technique_prerequisites`, `symptom_rules`. API: `/clinic`, `/techniques`, `/symptom-rules`.
- Phòng khám: giấy phép, phạm vi, giờ mở cửa, điện thoại, điện thoại trực, danh sách bệnh viện gần. Số cấp cứu luôn là 113.
- Trưởng khoa duyệt danh mục kỹ thuật và bảng chống chỉ định. Kỹ thuật chưa duyệt không dùng được trong lộ trình.
- Bảng phân mức dấu hiệu: Chỉ ghi nhận, Cần chú ý, Khẩn cấp; dùng chung cho chatbot, tập tại nhà, buổi tập. E1 đến E6 cố định ở mức Khẩn cấp, không hạ được. Chưa duyệt bảng thì khóa chức năng dùng bảng.
- Bảng có thêm ngưỡng huyết áp, mạch trước tập; hệ thống không tự điền.

### BE-07 Nhân sự
Bảng: `doctors`, `therapists`, `therapist_skills`, `practice_registrations`, `practice_hours`. API: `/staff`, `/staff/{account}/registrations`.
- Chỉ Quản trị tạo, khóa, mở khóa tài khoản nhân viên. Khóa thì không đăng nhập được, dữ liệu cũ giữ nguyên.
- Mỗi bác sĩ, KTV có giấy phép, phạm vi, loại (cơ hữu, cộng tác), giờ hành nghề, nơi làm khác. Chưa hoàn tất đăng ký hành nghề: không xếp ca, không gán được.
- Giờ ở phòng khám trùng giờ nơi khác: chặn lưu.
- Đổi giờ hoặc phạm vi: phiên bản đăng ký mới. Nhắc hạn báo Sở Y tế (10 ngày khi thêm người, 3 ngày làm việc khi nghỉ), xuất được danh sách.

### BE-08 Ca làm và khung giờ
Bảng: `work_shifts`; cần thêm bảng giờ rảnh của bác sĩ cộng tác nếu trạng thái nháp của `work_shifts` không đủ. API: `/availabilities`, `/shifts`, `/shifts/{shift}/confirmation`, `/slots`.
- Chỉ Trưởng khoa tạo, sửa, chốt ca. Ca theo buổi sáng, chiều, nằm trong giờ mở cửa và giờ đã đăng ký hành nghề.
- Bác sĩ cộng tác gửi giờ rảnh trước; ca của họ phải nằm trong giờ rảnh và họ tự xác nhận không trùng nơi khác.
- Ca chưa chốt không hiện ở bất kỳ API chọn người hay đặt lịch nào.
- Ca chốt chia thành khung (tạm 30 phút), mỗi khung có sức chứa (tạm 1). Khung đủ người thì không đặt thêm được, kể cả khi hai lễ tân đặt cùng lúc.

### BE-09 Kích hoạt, đăng nhập, quên mật khẩu
Bảng: `accounts`, `verification_codes`, `refresh_tokens`, `terms`, `consents`. API: `/auth/activation`, `/auth/login`, `/auth/password-reset`, `/accounts/{account}/activation-link`.
- Người bệnh đăng nhập bằng số điện thoại; một số là một tài khoản người bệnh.
- Người bệnh và nhân viên không tự đăng ký. Chỉ người nhà tự đăng ký, và phải có mã mời (BE-37). Bỏ đăng nhập Google (ADR-09). Frontend phải đổi cùng lúc.
- Đường dẫn kích hoạt dùng 1 lần, hạn 24 giờ. Lễ tân gửi lại cho người bệnh, Quản trị gửi lại cho nhân viên.
- Người bệnh, người đại diện, người nhà phải đồng ý điều khoản khi kích hoạt; nhân viên thì không. Đồng ý điều khoản không bật mục đích dữ liệu nào.
- OTP: 5 phút, sai tối đa 3 lần. OTP và đường dẫn lưu dạng băm. Nhân viên đặt lại mật khẩu bằng đường dẫn do Quản trị gửi.
- Đặt lại mật khẩu xong thì mọi thiết bị phải đăng nhập lại.
- Đổi số điện thoại của người bệnh: chỉ lễ tân làm, sau khi kiểm giấy tờ.
- Nhật ký giữ ít nhất 12 tháng, gồm cả đăng nhập sai nhiều lần.

### BE-10 Hồ sơ hành chính người bệnh
Bảng: `patients`, `patient_profile_versions`. API: `/patients`, `/patients/search`, `/patients/{patient}`, `/patients/{patient}/merge`.
- Phải tìm trước khi tạo: theo số điện thoại, giấy tờ, hoặc họ tên và ngày sinh. Tạo mới khi có hồ sơ có thể trùng thì trả `409` kèm danh sách để đối chiếu.
- Bắt buộc: họ tên, ngày sinh, số điện thoại, lý do đến khám. Thiếu số giấy tờ vẫn tạo được, bật `is_pending_id`.
- Khóa giấy tờ gồm loại, số, và quốc tịch nếu là hộ chiếu; mỗi khóa thuộc đúng 1 hồ sơ. Số điện thoại liên lạc được trùng.
- Bổ sung số giấy tờ mà trùng hồ sơ cũ: gộp vào hồ sơ cũ.
- Lễ tân chỉ đọc và sửa phần hành chính; API không trả dữ liệu chuyên môn cho lễ tân.
- Mỗi lần sửa là một phiên bản, nhật ký ghi tên trường đã đổi, không ghi giá trị.

### BE-11 Hồ sơ cấp cứu
Bảng: `emergency_records`, `patients`. API: `/emergency-patients`, `/emergency-patients/{patient}/identity`.
- Tạo được khi chưa có họ tên, giấy tờ, số điện thoại. Không tài khoản, không SMS, không gán bác sĩ, không buổi tập, không tái khám.
- Vẫn tạo được khi nhật ký lỗi.
- Biết danh tính: gộp vào hồ sơ thật. Quá hạn chờ (tạm 1 tháng): đóng, không xóa.
- Từ chối chuyển viện: lưu bản cam kết đã ký.

### BE-12 Năm mục đích đồng ý
Bảng: `terms`, `consents`. API: `/patients/{patient}/consents`.
- Mục đích: 1 tài khoản, 2 hỏi đáp AI, 3 chia sẻ người nhà, 5 AI đề xuất bài, 6 video. Số 4 bỏ trống. Mỗi mục chọn riêng; không trả lời là Không.
- Mỗi lựa chọn là một dòng mới: người ký, phiên bản điều khoản, cách ký, lễ tân hỗ trợ, thời gian. Không sửa, không xóa.
- Ký tay hoặc OTP về số của chính người ký. Số dùng chung thì không nhận OTP.
- Mục 1 quyết định `active` hay `restricted`. Rút có hiệu lực ngay. Rút mục 1 hoặc 3 thì kết thúc liên kết người nhà.
- Lưu bệnh án là thông báo, không phải lựa chọn.

### BE-13 Khả năng tự quyết và người đại diện
Bảng: `capacity_assessments`, `representatives`. API: `/patients/{patient}/capacity-assessments`, `/patients/{patient}/representatives`.
- Lễ tân chỉ gắn cờ cần đánh giá. Bác sĩ chính hoặc bác sĩ khám thay trong lượt đó ghi Có hoặc Không kèm lý do.
- Dưới 18 tuổi: không tự đồng ý. Tròn 18 tuổi thì nhắc đánh giá lại.
- Tối đa 1 người đại diện đang hiệu lực. Đổi người cần giấy tờ đúng loại, kết thúc người cũ và bật người mới trong một bước.
- Loại đại diện: người bệnh chọn, gia đình chọn, theo pháp luật hoặc ủy quyền, tổ chức chăm sóc, người tự nguyện giúp. Người tự nguyện giúp không được quyết việc điều trị.
- Người ký tạm và người đại diện do người bệnh hoặc gia đình chọn chỉ quyết việc điều trị; mục đích 2 đến 6 để tắt. Họ có được chọn mục 1 không: SRS chưa chốt, tạm chặn.
- Không có ai quyết: Trưởng khoa quyết từng việc, ghi lý do.

### BE-14 Tài khoản người bệnh và người đại diện
API: `/patients/{patient}/account`.
- Chỉ tạo khi hồ sơ `active` và không còn `is_pending_id`. Số đã là tên đăng nhập của người bệnh khác thì phải nhập số khác.
- Người không có tài khoản vẫn được khám, tập, đặt lịch như thường.
- Số của người đại diện đã có tài khoản thì liên kết, chưa có thì tạo.

### BE-15 Gán bác sĩ chính và mở đợt
Bảng: `assignments`, `treatment_episodes`, `assignment_requests`. API: `/patients/{patient}/doctor-candidates`, `/patients/{patient}/main-doctor`, `/doctor-waitlist`.
- Danh sách chọn: có phạm vi PHCN, tài khoản hoạt động, đang trong ca đã chốt, số đợt dưới giới hạn. Bác sĩ cơ hữu xếp trước; bác sĩ cộng tác cũng chọn được.
- Gán lần đầu mở luôn đợt `active`, cùng một transaction.
- Giới hạn tính các đợt `active`, `pending_close`, `closing`. Hai lễ tân gán cùng lúc không được làm vượt giới hạn.
- Chưa đặt giới hạn cho bác sĩ thì không gán được bác sĩ đó. `doctors.max_patients` đang bắt buộc có giá trị; cần cho phép để trống, vì 0 nghĩa là không nhận người bệnh.
- Không còn ai: vào danh sách chờ có thứ tự và hạn, báo Trưởng khoa.

### BE-16 Đổi bác sĩ chính
API: `/assignment-requests`, `/assignment-requests/{request}/decision`.
- Lễ tân tạo yêu cầu kèm lý do, Trưởng khoa duyệt hoặc từ chối có lý do. Trưởng khoa là bác sĩ cũ thì người duyệt thứ hai duyệt.
- Phải có bàn giao trước khi đổi. Đổi trong một bước, không hở, không chồng. Bác sĩ cũ mất quyền ngay; việc đang chờ chuyển sang bác sĩ mới.

## 6. Khám và lộ trình (BE-17 đến BE-26)

### BE-17 Quyền xem và mở màn khám
- Mở màn khám: chỉ bác sĩ chính, bác sĩ khám thay trong lượt đó, KTV có phân công (KTV lượng giá chỉ xem chẩn đoán, chỉ định và nhập điểm).
- Trưởng khoa xem được hồ sơ mọi người bệnh, chỉ xem; không thấy bản nháp, video, chat riêng. Mỗi lần xem ghi `ACCESS_GRANTED` trước khi trả dữ liệu; ghi lỗi thì không trả.
- Bỏ cờ Trưởng khoa thì mất quyền ngay ở lần gọi sau.

### BE-18 Lần khám
Bảng: `visits`, `clinical_records`, `clinical_findings`, `conditions`, `treatment_goals`. API: `/visits/{visit}/clinical-records`, `/episodes/{episode}/goals`.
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
- Bác sĩ chính ghi "đủ điều kiện ngoại trú: Có, Không" kèm lý do, bệnh nền, thuốc đang dùng, giấy ra viện hoặc lý do không có. Chưa ghi hoặc Không thì chặn lập lộ trình.

### BE-21 Xếp nhóm bài tập
Bảng: `techniques`, `technique_conditions`, `clinical_findings`.
- Hàm thuần: nhận hồ sơ khám mới nhất và bảng điều kiện đã duyệt, trả mỗi bài đúng 1 nhóm, xét theo thứ tự: Bị khóa, Chưa tới lúc, Thiếu dữ liệu, Thận trọng, Phù hợp.
- Bài không Phù hợp luôn kèm lý do, dữ liệu gây ra lý do và số quy trình.
- Chưa rõ thì vào Thiếu dữ liệu, không đoán là Phù hợp.
- Chống chỉ định theo vùng chỉ khóa bài tập vùng đó. ST-09, ST-10, ST-11 là các ca kiểm bắt buộc.
- Tài liệu không ghi chống chỉ định thì trả "tài liệu không ghi", không trả "an toàn".

### BE-22 Tạo bản nháp lộ trình
Bảng: `roadmap_versions`, `roadmap_items`. API: `/episodes/{episode}/roadmap-drafts`.
- Chỉ bác sĩ chính, trên đợt `active`. Thiếu điều kiện thì trả danh sách mục thiếu.
- Gọi AI chỉ khi mục đích 5 là Có. Gói gửi đi được dựng từ danh sách trường cho phép, không có định danh hay ghi chú tự do.
- Kết quả AI được kiểm lại: bài nằm trong nhóm Phù hợp, trích dẫn khớp. Mục không đạt bị bỏ và liệt kê cho bác sĩ.
- Lập thủ công dùng được khi không có AI; bài vẫn qua xếp nhóm, gắn nhãn "Doctor-Added".
- Thứ tự theo quan hệ "phải có trước". KTV, người bệnh, người nhà, Trưởng khoa không thấy bản nháp.

### BE-23 Duyệt lộ trình
API: `/roadmap-versions/{version}/approval`, `/rejection`.
- Chỉ bác sĩ chính. Lúc duyệt, máy chủ xếp nhóm lại từng bài theo hồ sơ mới nhất và kiểm nguồn lần cuối.
- Không duyệt được khi: còn bài Bị khóa, Chưa tới lúc hoặc Thiếu dữ liệu; bài Thận trọng thiếu lý do hoặc cách giữ an toàn; bài thiếu liều; bài tập ở nhà thiếu ngày tập hoặc số lần; nguồn hết hiệu lực hoặc tạm ngưng.
- Bài Thận trọng tắt sẵn, bật được kèm ghi chú, không cho tập ở nhà. "Tập ở nhà" mặc định tắt.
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
Bảng: `proposals`. API: `/episodes/{episode}/proposals`, `/proposals/{proposal}/decision`.
- Hai loại: đổi giai đoạn lâm sàng, chỉnh lộ trình đã duyệt. Tối đa 1 đề nghị đang chờ cho mỗi loại.
- Người gửi phải đang được phân công trị liệu. Bằng chứng đổi giai đoạn không quá 14 ngày.
- Chỉ bác sĩ chính quyết. Đồng ý đổi giai đoạn tạo phiên bản khám mới; đồng ý chỉnh lộ trình tạo bản nháp mới. Đổi bác sĩ thì đề nghị chuyển theo.

## 7. Tập, lịch, theo dõi, đóng đợt (BE-27 đến BE-38, BE-40 đến BE-42)

### BE-27 Chỉ định trị liệu và xếp KTV
Bảng: `therapy_orders`, `assignments`, `assignment_requests`.
- Chỉ bác sĩ chính ra chỉ định, trên đợt `active`, có lộ trình đã duyệt.
- Lễ tân xếp KTV đúng kỹ năng, có ca đã chốt, còn khung trống. Mỗi kỹ năng 1 KTV phụ trách. Không có ai thì vào danh sách chờ, báo bác sĩ chính.
- Đổi KTV trong một bước, có bàn giao. Tập thay chỉ có quyền trong buổi đó.

### BE-28 Tái khám và khám thay
Bảng: `visits`. API: `/episodes/{episode}/follow-ups`, `/visits/{visit}/covering-doctor`, `/visits/{visit}/patient-choice`.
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
Bảng: `therapy_sessions`, `exercise_sessions`, `symptom_reports`. API: `/therapy-sessions/{session}/check-in`, `/precheck`, `/results`.
- Chưa có lộ trình đã duyệt hoặc chưa đồng ý điều trị: buổi chỉ đánh giá.
- KTV chỉ mở được buổi mình phụ trách hoặc tập thay; thấy phần kỹ năng của mình, bài bị khóa, chống chỉ định đang có, kết quả tập ở nhà.
- Trước tập: huyết áp, mạch, dấu hiệu; so với ngưỡng đã duyệt, ngưỡng riêng của người bệnh chỉ được chặt hơn. Cần chú ý hoặc ngoài ngưỡng: không tập. Khẩn cấp: tạo cảnh báo, hướng dẫn 113.
- Kết quả từng bài: đủ, một phần, không tập kèm lý do. Sửa là phiên bản mới.
- Hết buổi không điểm danh: `missed`, trừ buổi đã hủy, người bệnh nằm viện, phòng khám đang mất kết nối.

### BE-31 Phiếu sự cố
Bảng: `incident_reports`.
- Tách khỏi hồ sơ; chỉ người lập và Trưởng khoa xem. Mức NC0 đến NC3. NC2, NC3 báo Trưởng khoa ngay. Nhắc hạn 60 ngày ghi cách phòng ngừa.

### BE-32 Tập tại nhà
Bảng: `roadmap_items`, `exercise_sessions`, `stored_files`. API: `/me/exercises/today`, `/exercise-marks`, `/exercise-videos`.
- Chỉ trả bài đã duyệt, được phép tập ở nhà, đúng ngày, không bị khóa, đã có đồng ý điều trị và có địa chỉ nơi tập.
- Đánh dấu phải có xác nhận; lưu người nhập, giờ thật, giờ nhận. Bài đã dừng mà đánh dấu gửi muộn: vẫn lưu, báo bác sĩ chính.
- Video cần mục đích 6, tối đa 2 phút và 100 MB; chỉ người bệnh, bác sĩ chính, KTV phụ trách, người nhà có G2 xem; mỗi lần xem ghi nhật ký; xóa file khi đóng đợt.
- Bỏ tập: 3 ngày phải tập liên tiếp báo KTV; dưới 50% trong 7 ngày báo bác sĩ chính (cần ít nhất 3 ngày phải tập). Không bao giờ báo người nhà.
- API trang chủ trả một trong bốn tình trạng: chưa có lộ trình, có lộ trình, tạm dừng, đợt đã đóng.

### BE-33 Cảnh báo
Bảng: `alerts`, `symptom_reports`, `exercise_locks`, `contact_attempts`. API: `/symptom-reports`, `/alerts`, `/alerts/{alert}/acceptance`, `/result`, `/unlock`.
- Mức theo bảng đã duyệt, không dùng AI. Khẩn cấp và Cần chú ý: khóa bài còn lại, tạo cảnh báo. Đang có cảnh báo mở thì gộp vào, nặng hơn thì nâng mức.
- Gửi bác sĩ chính; ngoài ca thì thêm một bác sĩ trực. Ngoài giờ mở cửa: hạn tính từ lúc mở cửa. Có hạn nhận và hạn ghi kết quả riêng từng mức; quá hạn báo Trưởng khoa, vắng thì báo mọi bác sĩ trong ca.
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
Bảng: `episode_closures`, `discharge_checklists`, `visits`. API: `/episodes/{episode}/closure`.
- Chỉ bác sĩ chính đóng, bắt buộc 1 trong 8 lý do. Hoàn thành, chuyển tuyến, đã mất, ngoài phạm vi, thay đổi tình trạng: đóng thẳng. Mất liên lạc, xin dừng chưa ký, bác sĩ ngừng điều trị: Trưởng khoa duyệt.
- Xin dừng đã ký thì đóng ngay; chưa ký thì chờ 14 ngày, không ghi như đã ký. Bác sĩ ngừng điều trị: báo trước ít nhất 14 ngày.
- Danh mục kiểm chỉ cho lý do Hoàn thành; thiếu mục thì ghi lý do. `closed` khi bác sĩ ký tóm tắt.
- Đợt sau: tiếp nối khi đóng vì mất liên lạc hoặc xin dừng chưa quá 90 ngày, còn lại là đợt mới. "Thay đổi tình trạng" đóng và mở trong một bước.
- Sau khi đóng đợt, phân công còn tới mốc muộn nhất: 90 ngày, hết hạn theo dõi tại nhà, xong hẹn tái khám. Kết thúc ngay nếu lý do đóng là chuyển tuyến, bác sĩ ngừng điều trị, ngoài phạm vi, đã mất.
- Tập tại nhà sau khi đóng: chỉ khi hoàn thành hoặc xin dừng và bác sĩ cho tập tiếp; có ngày kết thúc, tối đa 6 tháng; không video.
- Người bệnh đã mất: theo BE-34, rồi đóng thẳng, không cần cam kết, danh mục kiểm hay tái khám.
- Trưởng khoa cũng là bác sĩ chính của ca: người duyệt thứ hai duyệt (chọn sẵn ở BE-04).
- Đóng đợt thì phát sự kiện để xóa video và để phần AI xóa chat (CS-09).
- Xuất file phiếu khám, phiếu buổi tập, tóm tắt để đưa vào bệnh án gốc.

### BE-37 Liên kết người nhà
Bảng: `caregiver_links`. API: `/patients/{patient}/caregiver-invites`, `/caregiver-links`.
- Người kiểm soát là người bệnh tự quyết được, hoặc người đại diện theo pháp luật. Người ký tạm và người đại diện do gia đình chọn không được mời hay duyệt.
- Người nhà chưa có tài khoản thì đăng ký bằng số điện thoại, OTP và mã mời, đồng ý điều khoản; không có mã thì không đăng ký được. Cần mục đích 3 và hồ sơ không `restricted`. Mã dùng 1 lần, hạn 48 giờ. Liên kết `pending` quá hạn thì `expired`.

### BE-38 Quyền người nhà và quyền xem của người bệnh
Bảng: `caregiver_permissions`, `access_logs`. API: `/caregiver-links/{link}/permissions`, `/me/access-logs`, `/me/records`.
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
API: `/staff/{account}/offboarding`.
- Liệt kê người bệnh, lịch hẹn, buổi tập, đề nghị, cảnh báo đang chờ, và người đang theo dõi sau khi đóng đợt. Còn việc chưa chuyển thì chưa hoàn tất được.
- Chưa có người thay hoặc giấy phép hết hiệu lực: tạm dừng dịch vụ thuộc phạm vi của người đó.
- Hoàn tất thì khóa đăng nhập, giữ hồ sơ và nhật ký.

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

## 9. Còn chờ trả lời

Không chặn việc viết code. Làm theo SRS trước, sửa khi có trả lời.

| Điểm | Đang làm theo |
|---|---|
| Người ký tạm có được chọn mục đích 1 không (SRS 8.6) | Chặn |
| Lễ tân có được xếp KTV không (mentor câu 3) | Được |
| Bài Thận trọng có được tập ở nhà không (mentor câu 4) | Không |
| OTP có được coi là cam kết bằng văn bản không (mentor câu 6) | Nhận OTP, trừ số dùng chung |
| Nhà cung cấp SMS | Ghi ra log khi phát triển |

## 10. Điều khoản và chính sách dữ liệu (SRS mục 8)

`rules.tsv` chỉ theo dõi mã `BR` và `QC`. Mã `DK` (điều khoản) và `CS` (chính sách) phần lớn dẫn lại các quy tắc đó nên không theo dõi riêng. Về thời hạn lưu (CS-09): bệnh án 10 năm, người đã mất 30 năm; backend không có chức năng xóa bệnh án, bằng chứng đồng ý hay nhật ký xem.

SRS mục 8.5 ghi các việc dưới đây đã hứa trong điều khoản nhưng **chưa có quy tắc**, nên chưa có trong danh sách việc. Cần bổ sung vào SRS trước khi dùng thật:

- Khóa tài khoản người bệnh khi vi phạm, kèm lý do (DK-11).
- Báo trước 15 ngày và hỏi lại khi đổi điều khoản (DK-13, CS-14).
- Đăng điều khoản trong ứng dụng (DK-13).
- Nhận và trả lời khiếu nại (DK-14).
- Nhận yêu cầu xem, sửa, hạn chế, xóa dữ liệu theo hạn (CS-11).
- Xóa chat AI khi đóng đợt (CS-09): backend phát sự kiện, phần AI xóa.
- Báo khi lộ dữ liệu trong 72 giờ (CS-13).

## Phụ lục A. Con số cấu hình

"Gợi ý" là giá trị tạm trong SRS mục 7.1, chỉ có hiệu lực sau khi được lưu. "Trống" là phải nhập.

| Khóa | Gợi ý | Dùng ở |
|---|---|---|
| Giới hạn đợt của từng bác sĩ (`doctors.max_patients`) | Trống | BE-15 |
| `missed_sessions_limit` | Trống (nhóm đề xuất 3) | BE-29, BE-35 |
| `reassess_after_absent_days` | Trống (đề xuất 14) | BE-35 |
| `barthel_worsening_points` | Trống (đề xuất 10) | BE-25 |
| `caregiver_link_pending_days` | Trống | BE-37 |
| `waitlist_days` | Trống | BE-15, BE-27 |
| `hours_change_report_days` (báo Sở Y tế khi chỉ đổi giờ làm) | Trống | BE-07 |
| Ngưỡng huyết áp, mạch (`symptom_rules`) | Trống | BE-30 |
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
| `alert_caution_accept_minutes`, `alert_caution_result` | 60, trong ngày làm việc | BE-33 |
| `alert_caution_call_attempts` | 3 | BE-33 |
| `hospital_label_days` | 30 | BE-34 |
| `video_max_seconds`, `video_max_megabytes` | 120, 100 | BE-32 |
| `evidence_max_days` | 14 | BE-26 |
| `pending_reminder_working_days` | 2 | BE-23, BE-26 |
| `late_change_hours` | 24 | BE-28, BE-29 |
| `slot_minutes`, `slot_capacity` | 30, 1 | BE-08 |
| `paper_mode_after_minutes`, `backfill_urgent_hours` | 10, 1 (việc khác: hết ngày làm việc kế tiếp) | BE-40 |
| `offline_exercise_hours` (backend trả cho ứng dụng) | 24 | BE-32 |
| `file_link_minutes` | 5 | BE-05 |

Con số của phần AI, sao lưu, khóa mã hóa và diễn tập ở mục 7.1 không nằm trong bảng này vì không do API nghiệp vụ dùng.

Hạn OTP (5 phút, 3 lần), đường dẫn kích hoạt (24 giờ) và mã mời (48 giờ) là quy tắc, không phải cấu hình của phòng khám.
