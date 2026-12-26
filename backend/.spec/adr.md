# Quyết định thiết kế backend

Mỗi mục ghi quyết định, lý do và điều kéo theo. Thêm mục mới, không sửa mục cũ; thay đổi thì ghi "Thay ADR-…".

## ADR-01 SRS-V3 là chuẩn
**Quyết định (27/12/2026):** code, bảng và API làm theo SRS-V3 bản 27/12/2026 cả nhóm đã duyệt. Chỗ code đang khác thì sửa code.
**Kéo theo:** chỗ SRS ghi là chờ mentor vẫn làm theo SRS trước (mục 9 của `spec.md`).

## ADR-02 Không làm ba luồng AI và tài liệu
**Quyết định (27/12/2026):** CAP-67, 68, 69 nằm ngoài. Backend chỉ có phần giao tiếp (BE-39) và phải chạy đủ khi chưa có AI.
**Lý do:** SRS cho bác sĩ lập lộ trình thủ công (BR-63-11). Nhánh `guideline-library` là bản thử nghiệm.

## ADR-03 Theo dõi quy tắc bằng bảng và kiểm bằng `cargo test`
**Quyết định:** `rules.tsv` liệt kê mọi quy tắc của SRS. `tests/spec.rs` đọc bảng này và báo lỗi khi thiếu quy tắc, việc không tồn tại, hoặc quy tắc ghi "done" mà không có test.
**Lý do:** nằm trong `cargo test` nên CI hiện có tự chạy, không cần cài thêm gì.
**Giới hạn:** bảng chỉ có mã `BR` và `QC`; mã `DK`, `CS` ở mục 8 SRS không được theo dõi (mục 10 của `spec.md`). Chỉ kiểm được test có tồn tại. Test có kiểm đúng quy tắc không là việc của người review.

## ADR-04 Nhật ký trong cùng transaction, trừ việc cấp cứu
**Quyết định:** thao tác và nhật ký cùng một transaction. Với việc ở QC-25, thao tác được lưu trước; nếu ghi `access_logs` lỗi thì sự kiện vào bảng chờ và được ghi bù.
**Lý do:** SRS yêu cầu không ghi được nhật ký thì thao tác thất bại, nhưng cấp cứu không được chờ nhật ký.
**Giới hạn:** cơ sở dữ liệu ngừng hẳn thì không lưu được gì. Lúc đó ứng dụng giữ việc trên máy và gửi lại (QC-30).

## ADR-05 Quyền hai lớp
**Quyết định:** quyền theo vai trò dùng hệ `permission_nodes` đang có. Quan hệ với người bệnh (bác sĩ chính, khám thay, KTV phụ trách, tập thay, bác sĩ giữ cảnh báo, người nhà theo nhóm) kiểm bằng policy đọc dữ liệu hiện tại, không lưu thành quyền.
**Lý do:** đổi bác sĩ, hết buổi hoặc gỡ liên kết phải mất quyền ngay. Lưu thành quyền thì dễ quên thu hồi.
**Kéo theo:** không lưu tạm (cache) kết quả lớp 2. `SUPER_ADMINS` hiện có mọi quyền theo vai trò; lớp 2 vẫn phải chặn họ đọc bệnh án.

## ADR-06 Thiếu cấu hình thì khóa chức năng
**Quyết định:** đọc cấu hình qua một hàm trả lỗi `setting_missing` khi chưa có giá trị đã lưu. Không đặt giá trị mặc định trong code hay migration.
**Kéo theo:** test của chức năng phải có một ca thiếu cấu hình.

## ADR-07 Thêm phiên bản, không ghi đè
**Quyết định:** dữ liệu chuyên môn, đồng ý, quyền người nhà, cấu hình: mỗi lần đổi là dòng mới có `version_no`. Chỉ các cột kết thúc (ngày kết thúc, người duyệt) được điền sau.
**Kéo theo:** quy tắc "chỉ một dòng đang hiệu lực" đặt bằng unique index có điều kiện ở cơ sở dữ liệu, không chỉ kiểm trong code.

## ADR-08 Giờ
**Quyết định:** lưu UTC. Ngày, buổi, ngày làm việc tính theo giờ Việt Nam và giờ mở cửa trong cấu hình. Code lấy giờ qua `laravel::now()` để test đặt được giờ.

## ADR-09 Tự đăng ký chỉ dành cho người nhà, bỏ đăng nhập Google
**Quyết định:** tài khoản người bệnh do quầy tạo (BE-14), tài khoản nhân viên do Quản trị tạo (BE-07). Người nhà tự đăng ký bằng số điện thoại và OTP, bắt buộc có mã mời còn hạn (BE-37).
**Lý do:** BR-107-01, BR-107-02, BR-70-04. SRS không có đăng nhập Google. SRS không ghi rõ phải kiểm mã trước khi tạo tài khoản; backend kiểm trước để không ai tạo được tài khoản khi chưa được mời.
**Kéo theo:** frontend đang dùng hai cách này nên phải đổi cùng lúc. Quản trị đầu tiên vẫn vào được nhờ `SUPER_ADMINS`, nhưng cần một lệnh tạo tài khoản đó.

## ADR-10 Harness tự đủ
**Quyết định:** `harness/verify.sh` chỉ cần Bash, Rust và Docker. Nó chạy đúng các bước của CI và luôn dùng cơ sở dữ liệu cục bộ trong Docker, không đọc `DATABASE_URL` của máy.
**Lý do:** ai trong nhóm cũng chạy được, và không thể vô tình chạy test vào cơ sở dữ liệu thật.
