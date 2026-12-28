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

## ADR-11 Hợp đồng API và port để các bên làm song song
**Quyết định:** `port/contract/` ghi mọi API bằng OpenAPI, mỗi luồng một file. `port/mock/` trả dữ liệu ví dụ từ chính các file đó. `port/*.rs` là trait mà luồng này cần ở luồng khác, kèm bản giả dùng tới khi có bản thật.
**Lý do:** frontend và mobile không phải chờ backend; hai người làm hai luồng backend không phải chờ nhau, và ít khi sửa cùng một file.
**Kéo theo:** hợp đồng viết trước code, nên có thể sai khi làm thật. Khi đó sửa hợp đồng trong cùng thay đổi với code. `tests/contract.rs` giữ API `live` khớp với API đang chạy; `tests/port.rs` không cho việc đã đóng còn dùng bản giả.
**Giới hạn:** bản giả chỉ chạy ở `local` và `testing`. Nơi khác, luồng cần nó trả lỗi 500 thay vì dữ liệu giả. Vì vậy một luồng chỉ được bật cho người dùng khi mọi port nó dùng đã nối thật.

## ADR-12 Ba loại cấu hình (Thay ADR-06 ở phần giá trị mặc định)
**Quyết định (27/12/2026):** mỗi khóa cấu hình là "phải nhập", "gợi ý" hoặc "mặc định". Hai loại đầu vẫn theo ADR-06: chưa lưu thì khóa chức năng. Loại "mặc định" có giá trị chạy ngay, khai báo ở cùng một chỗ với danh sách khóa.
**Lý do:** nhóm chốt ba lựa chọn của Trưởng khoa có mặc định (lễ tân xếp KTV; bài thận trọng không tập ở nhà; giấy ra viện không bắt buộc). Các số kỹ thuật như đăng nhập cũng chạy ngay từ lúc cài đặt, vì chưa có chúng thì chưa ai đăng nhập an toàn được (BR-106-11).
**Kéo theo:** con số chuyên môn không bao giờ thuộc loại "mặc định".

## ADR-13 Một tài khoản, hai phần
**Quyết định (27/12/2026):** nhân viên cũng là người bệnh hoặc người nhà thì dùng một tài khoản, có phần Làm việc và phần Cá nhân. Mỗi phiên ghi đang ở phần nào (`refresh_tokens.area`). Lớp 2 chặn quyền nhân viên trên hồ sơ của chính người đó.
**Lý do:** một số điện thoại là một tài khoản. Nghỉ việc chỉ được tắt phần Làm việc.
**Kéo theo:** "khóa vì nghỉ việc" và "khóa cả tài khoản" là hai trạng thái khác nhau. `accounts.suspended_at` hiện khóa cả tài khoản nên không dùng cho nghỉ việc được.

## ADR-14 Phiên đăng nhập là một tài nguyên
**Quyết định (27/12/2026):** `POST /api/auth/session` là đăng nhập, `DELETE /api/auth/session` là đăng xuất, `POST /api/auth/session/tokens` là làm mới. Tạo mới trả 201, xóa trả 204.
**Lý do:** REST đặt tên theo thứ được tạo hay xóa, không theo hành động. Làm mới là POST vì mỗi refresh token chỉ dùng một lần, gửi lại không cho cùng kết quả; PUT đòi gửi lại phải như nhau.
**Kéo theo:** `/login`, `/refresh`, `/logout` còn chạy và được đánh dấu `deprecated`, vì web đang gọi. Web và mobile chuyển xong thì xóa ba route cũ cùng test của chúng.

## ADR-15 Gửi lại PUT không báo lỗi
**Quyết định (27/12/2026):** PUT đặt một trạng thái. Trạng thái đã đúng như yêu cầu thì trả kết quả như lần đầu và không làm gì thêm. `409` chỉ khi nội dung khác hoặc sai trạng thái. PUT không trả `201`.
**Lý do:** điện thoại mất mạng sau khi máy chủ đã làm xong sẽ gửi lại; báo lỗi lúc đó khiến người dùng tưởng chưa xong. HTTP cũng quy định PUT gửi lại phải cho cùng kết quả.
**Kéo theo:** mỗi API PUT cần một test gửi hai lần: lần hai trả như lần đầu, số phiên bản, nhật ký và thông báo không tăng. Việc duyệt hoặc từ chối dùng chung một đường dẫn `/decision`.

## ADR-16 Đưa thư viện hướng dẫn và trợ lý vào `main` (Thay ADR-02)
**Quyết định (28/12/2026):** nhánh `guideline-library` được merge vào `main`: thư viện hướng dẫn của Bộ Y tế, trợ lý hỏi đáp trên các hướng dẫn đã xuất bản, và Prelude Studio (BE-50).
**Kéo theo:** hướng dẫn nằm ở các bảng `guidelines`, `guideline_*`, tách khỏi `documents`, `document_sections`. Chưa quyết định gộp hai bên. 15 luồng vận hành vẫn phải chạy đủ khi không có AI, và BE-39 vẫn là phần giao tiếp của chúng.

## ADR-17 Phân quyền chỉ dựa vào `permission_nodes` (Hoãn BE-04 và ADR-13)
**Quyết định (28/12/2026):** gỡ phần Làm việc và Cá nhân của phiên, API Trưởng khoa và ủy quyền, và các luật viết riêng cho vai trò `admin`. Mọi quyền chỉ do các node gán cho tài khoản hoặc vai trò quyết định; `SUPER_ADMINS` có mọi quyền.
**Lý do:** đơn giản hóa backend.
**Kéo theo:** `SUPER_ADMINS` và ai được cấp `*` lại xem được bệnh án, trái bảng 3.2 của SRS, nên phải chặn lại trước khi có dữ liệu người bệnh thật. Migration `2026_12_28_120000` đã chạy nên giữ nguyên: bảy vai trò của phòng khám vẫn còn, nhưng giờ là vai trò thường, sửa và xóa được.

## ADR-18 Khi nào hỏi lại đồng ý điều trị
**Quyết định (28/12/2026):** bản lộ trình mới phải hỏi lại khi có bài mới, có bài từ Phù hợp thành Thận trọng, có bài mới được tập ở nhà, hoặc bài tập ở nhà thêm ngày hay thêm số lần mỗi ngày. Các bản khác dùng tiếp lần đồng ý của bản trước (`roadmap_versions.consent_root_id`).
**Lý do:** BR-64-16 đòi hỏi lại khi thêm kỹ thuật hoặc rủi ro, không hỏi khi chỉ giảm liều, bỏ bài hay đổi thứ tự. Bốn dấu hiệu trên là những gì so được bằng dữ liệu có cấu trúc.
**Giới hạn:** liều là chữ tự do nên hệ thống không nhận ra liều tăng. Bác sĩ tăng liều thì tự hỏi lại người bệnh.

## ADR-19 Đổi giờ giữ nguyên mã lịch
**Quyết định (28/12/2026):** đổi giờ một lần khám hay buổi tập thì dòng cũ giữ mã và nhận giờ mới; giờ cũ được chép sang một dòng `cancelled`, lý do `rescheduled`, nối bằng `replaces_*`. Danh sách lịch không hiện các dòng chép này.
**Lý do:** BR-105-13 đòi giữ bản cũ. Màn hình, thông báo và việc gọi điện đang trỏ tới mã lịch nên mã không được đổi.
**Kéo theo:** đếm số buổi hủy phải bỏ qua `rescheduled`.

## ADR-20 Quyền của người điều trị
**Quyết định (28/12/2026):** API cho bác sĩ và KTV kiểm cả hai lớp của ADR-05. Trong code, mỗi quan hệ ghi kèm quyền cần có (`Party::MainDoctor(quyền)`); mất một trong hai là mất quyền vào. Danh sách không gắn với một người bệnh thì thiếu quyền là `403`, có quyền mà không phụ trách ai thì rỗng.

| Quyền | Vai trò | Dùng cho |
|---|---|---|
| `patients.roadmaps.view` | bác sĩ, KTV | Xem lộ trình, các bản, chỉ định, bàn giao, yêu cầu đổi bác sĩ |
| `patients.roadmaps.approve` | bác sĩ | Duyệt, từ chối, giữ, tạm dừng lộ trình; xác nhận giai đoạn; ghi đồng ý điều trị |
| `patients.therapy_orders.manage` | bác sĩ | Ra và hủy chỉ định; xếp KTV khi Trưởng khoa giao việc đó cho bác sĩ chính |
| `patients.proposals.send` | KTV | Gửi đề xuất |
| `patients.proposals.decide` | bác sĩ | Quyết định đề xuất |
| `patients.visits.manage` | bác sĩ | Xem, đặt, đổi, hủy lịch khám của người bệnh mình phụ trách |
| `patients.handovers.write` | bác sĩ, KTV | Viết bàn giao |
| `appointments.manage`, `appointments.staff.assign`, `patients.treatment_consents.record` | lễ tân | Việc ở quầy, với mọi người bệnh |
| `data_breaches.report` | lễ tân, bác sĩ, KTV, Curator | Báo sự cố lộ dữ liệu |
| `data_breaches.*` | quản trị | Báo và theo dõi sự cố |

**Kéo theo:** ba quyền ở quầy không kèm quan hệ với người bệnh, nên không cấp cho bác sĩ hay KTV: có là mở được mọi người bệnh. Tài khoản bác sĩ, KTV phải được gán vai trò thì mới dùng được API. Trưởng khoa và người duyệt thứ hai vẫn kiểm qua `port::heads` cho tới khi làm BE-04.
