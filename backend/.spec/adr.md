# Quyết định Kiến trúc (ADR) — PreludeHealth Go Backend

## ADR-01: Chuyển sang Pure Permission-Based Auth System
- **Bối cảnh**: Mô hình cũ trộn lẫn permission động với các role phòng khám cố định (`BuiltInRoles`, `Work/Personal` area, `DepartmentHead`/`HeadDelegations`), gây phức tạp và rẽ nhánh kiểm quyền ở nhiều nơi.
- **Quyết định**: Mọi kiểm quyền trong hệ thống chỉ dựa trên **permission nodes** (hỗ trợ wildcard, allow/deny, `context` scope, `expires_at`) kết hợp **role inheritance** có kiểm tra chống vòng lặp (`role_parents`). Bỏ hoàn toàn hardcode theo tên role và bỏ phân vùng phiên `work`/`personal`.
- **Hệ quả**: Thêm vai trò hay chính sách mới không cần sửa code; kiểm quyền đồng nhất trên mọi vertical slice.

## ADR-02: Vertical Slice Architecture (Agent-First)
- **Quyết định**: Tổ chức mã nguồn theo từng tính năng (`internal/features/<slice>/`) thay vì tách lớp ngang (`handlers/`, `services/`, `repositories/`). Mỗi slice chứa trọn vẹn Huma endpoints, DTO, domain logic và unit test; `internal/platform/` chỉ giữ các primitive dùng chung thực sự (`config`, `db`, `audit`, `authn`, `ratelimit`, `rbac`, `mailer`, `storage`).
- **Lý do**: Giảm nhiễu ngữ cảnh khi cả con người lẫn AI coding agents đọc/sửa một tính năng, không phải nhảy qua nhiều thư mục.

## ADR-03: Go Native First — Huma v2 (`net/http`) + Ent + Goose
- **HTTP**: Dùng `github.com/danielgtaylor/huma/v2` với adapter `humago` trên `net/http.ServeMux` chuẩn của Go. Không dùng router bên thứ ba.
- **ORM & Migration**: Dùng `entgo.io/ent` cho schema & truy vấn type-safe, kết hợp SQL migrations có phiên bản (xem ADR-07).
- **Auth & Storage**: Tự cài đặt gọn nhẹ bằng Go stdlib + `x/crypto/argon2` + `golang-jwt/jwt/v5` (Argon2id, HS256 JWT, Imgproxy HMAC-SHA256, Resend HTTP client) thay vì dùng auth framework không tương thích Ent. S3 dùng AWS SDK v2 (`storage.S3`).
- **AI**: Chat dùng Grafana AI SDK với provider `anthropic`, đọc PDF dùng Anthropic SDK, vector của hướng dẫn gọi thẳng `/v1/embeddings` bằng `net/http` (xem ADR-10, ADR-11).

## ADR-04: Sinh TypeScript Client SDK từ OpenAPI 3.1
- **Quyết định**: Huma v2 tự sinh đặc tả OpenAPI 3.1 qua `cmd/openapi` mà không cần kết nối DB. Frontend sinh TypeScript types/client từ đặc tả này (`openapi-typescript` / `openapi-fetch`) thay vì viết tay DTO hoặc phụ thuộc vào client SDK của bên thứ ba.

## ADR-05: Append-Only Audit Log trong cùng Transaction
- **Quyết định**: Mọi thay đổi dữ liệu và phân quyền đều ghi `access_logs` trong cùng `db.WithTx`. PostgreSQL trigger chặn mọi thao tác `UPDATE`, `DELETE` và `TRUNCATE` trên `access_logs`.

## ADR-06: Không giữ Legacy Backward Compatibility
- **Quyết định**: Chỉ hỗ trợ Argon2id (bỏ legacy bcrypt), chỉ giữ tài nguyên phiên `/api/auth/session` (bỏ alias `/login`, `/refresh`, `/logout`), bỏ Google OAuth, và chỉ giữ trong `ent/schema/` những bảng đang được sử dụng thực tế.

## ADR-07: Goose chạy migration, Ent sinh migration
- **Quyết định**: `cmd/migration` dùng API versioned migration của Ent (`NamedDiff`, `ModeReplay`, thư mục định dạng Goose) để sinh file SQL từ `ent/schema/`. Server nhúng các file đó và chạy bằng Goose Provider với session lock của PostgreSQL. Chỉ hỗ trợ PostgreSQL.
- **Lý do**: Image production chỉ có một binary, không cần cài Atlas CLI trên máy dev, CI hay server. Trigger và function viết tay bằng SQL thường, không cần Atlas Pro.
- **Hệ quả**: `atlas.sum` giữ checksum; sửa migration bằng tay phải chạy `go run ./cmd/migration -rehash`. Test tự so migration với `ent/schema/`.

## ADR-08: Chỉ được thay đổi quyền mình đang có
- **Bối cảnh**: Người có `roles.update` hoặc `accounts.permissions.manage` có thể tự cấp cho mình `*`.
- **Quyết định**: Mọi thay đổi quyền kiểm tra người thực hiện đang có toàn bộ quyền bị ảnh hưởng, gồm cả quyền bị chặn vì gỡ một lệnh chặn cũng là cấp quyền.

## ADR-09: Xuất bản hướng dẫn bằng goroutine, trạng thái trong PostgreSQL
- **Quyết định**: Không dùng hàng đợi riêng. `guidelines.Publisher` hỏi database mỗi 3 giây để tìm bản được yêu cầu xuất bản, thử lại khi mô hình embedding lỗi, rồi ghi lỗi lên bản đó.
- **Lý do**: Đây là công việc nền duy nhất và hiếm khi chạy; `publish_requested_at` và `embedding_model` đã đủ để biết còn việc gì.
- **Hệ quả**: Khi hai server chạy cùng lúc lúc deploy, tệ nhất là vài đoạn được tạo vector hai lần. Database cần extension `vector`.

## ADR-10: Chat dùng Grafana AI SDK
- **Quyết định**: Slice `chat` dùng `github.com/grafana/ai-sdk` với provider `anthropic` để gọi Claude qua Messages API (`CHAT_MODEL`), chạy tool và stream về trình duyệt. Anthropic không có embedding, nên `guidelines.Embedder` gọi thẳng `/v1/embeddings` của gateway bằng `net/http`.
- **Lý do**: SDK nói đúng giao thức của `@ai-sdk/react` và được test với đúng phiên bản web đang dùng, nên không phải tự viết vòng lặp tool và lớp chuyển đổi SSE. Dùng thẳng Messages API thay vì định dạng của OpenAI để giữ nguyên phần suy luận của Claude giữa các bước.
- **Hệ quả**: SDK còn ở bản alpha nên ghim phiên bản, và chạy lại `internal/api/chat_test.go` khi nâng cấp. Bản đầu giữ đơn giản: không có mô hình sàng lọc câu hỏi như backend Rust, phạm vi trả lời do prompt quy định.
- **Cổng gọi AI**: `config.MayCallAI` là chỗ duy nhất quyết được gọi hay không, theo danh sách nhà cung cấp đã duyệt; mặc định trống. Nó chặn theo tên mô hình. Việc bắt cổng trung gian không lưu dữ liệu, không huấn luyện và chỉ đi tới đúng nhà cung cấp đó chưa làm, phải làm trước khi dùng dữ liệu thật.

## ADR-11: Đọc PDF bằng mô hình ngôn ngữ, từng trang một
- **Quyết định**: `documents.Processor` dựng mỗi trang thành ảnh xám 200 DPI bằng PDFium (WebAssembly) và gửi cho `OCR_MODEL` (mặc định `anthropic/claude-haiku-5.5`, tắt suy luận) qua Message Batches của Vercel AI Gateway bằng Anthropic SDK (SDK tự gửi lại khi lỗi tạm thời), mỗi lô tối đa 15 MB (khoảng 60 trang). Mã các lô đang chờ nằm ở `documents.batch_ids`; cứ 30 giây kiểm tra một lần (lịch chạy do `gocron` quản lý, tạo ở `cmd/server`, mỗi việc không chạy chồng lên chính nó), lô nào xong thì lưu Markdown của từng trang. Chạy nền như ADR-09, trạng thái nằm trong PostgreSQL. `Idempotency-Key` lấy từ tài liệu, lần yêu cầu và trang đầu của lô, nên máy chủ dừng giữa lúc gửi cũng không trả tiền hai lần.
- **Lý do**: Lớp chữ của PDF Bộ Y tế bị lỗi font nên chỉ ảnh là đáng tin. Trên 20 trang của `HD_2014.pdf` (6.342 từ), cấu hình này sai 0 đến 3 từ mỗi lần chạy, không sai số. Giá gọi từng trang khoảng 1 USD mỗi 1.000 trang, gửi theo lô bằng một nửa. Ảnh 150 DPI rẻ hơn không đáng kể nhưng nhầm dấu tiếng Việt nhiều hơn.
- **Hệ quả**: Kết quả không có ngay, một lô có thể mất tới 24 giờ. Đổi sang nhà cung cấp không có Message Batches thì phải viết lại `reader.go`. Mô hình có thể thay một từ bằng từ khác nghe vẫn hợp lý, nên người duyệt phải so với PDF. Chưa đối chiếu tự động với lớp chữ.

## ADR-12: Quyền trên người bệnh cần cả permission và quan hệ
- **Bối cảnh**: PR 9 (backend Rust) dựa vào tên role và một Trưởng khoa cố định. Backend này chỉ có permission (ADR-01), nhưng permission đơn thuần sẽ mở hồ sơ của mọi người bệnh.
- **Quyết định**: `care.Clinic.Require` kiểm tra permission cùng quan hệ hiện tại với người bệnh. Mỗi quyền của Trưởng khoa là một permission riêng, thông báo gửi cho mọi người có quyền đó. `SUPER_ADMINS` xem được mọi hồ sơ, nhưng mỗi lần xem được ghi lại. Riêng bản nháp lộ trình thì không (SRS, BR-63-01 và BR-64-01): chỉ bác sĩ chính xem, soạn và duyệt.
- **Hệ quả**: Người có liên quan không tự duyệt yêu cầu của mình, trừ khi không còn ai khác có quyền. Quan hệ được đọc lại ở mỗi request, không cache. KTV chỉ lượng giá là quan hệ riêng, không phải KTV điều trị: mỗi nơi muốn cho họ vào phải ghi rõ, nên phần mới mặc định đóng với họ.

## ADR-13: Phần chưa xây dựng là interface trả 503
- **Quyết định**: Điều trị gọi các phần chưa có qua `care.Ports`. Bản chạy thật nối phần đã có trong `api.NewClinic`; phần còn lại là `care.Unconnected()`, luôn trả `503`; bản giả lập chỉ có trong test.
- **Lý do**: Không đoán thay phần an toàn: thiếu phần cần đến thì từ chối, chứ không coi là đạt.
- **Ngoại lệ (lịch nghỉ)**: `DaysOff` chưa có phần quản lý nhưng bản chạy thật không trả `503`: `api.NewClinic` nối `care.WeeklyDaysOff`, vì trả `503` sẽ chặn việc nhận khiếu nại và mọi việc nhắc, còn đếm không trừ ngày nghỉ thì hạn luật định chỉ có thể sớm hơn. Phần demo (`internal/demo`: lịch nghỉ mẫu, đồng ý từng mục đích, liên kết người nhà, AI gợi ý lộ trình) chỉ bật khi `APP_ENV=local` và `DEMO_PARTS`; server từ chối khởi động nếu đặt `DEMO_PARTS` ở môi trường khác.

## ADR-14: Nhắc việc bằng `gocron`, không có hàng đợi
- **Quyết định**: `api.ScheduleReminders` chạy các việc kiểm tra định kỳ. Mỗi lần nhắc được lưu cùng việc cần nhắc, nên khởi động lại không nhắc hai lần. Thông báo và nhật ký ghi trong cùng transaction với thay đổi.
- **Hệ quả**: Bỏ hộp thư SMS và hàng đợi nhật ký của các PR Rust. Nhật ký không ghi được thì thay đổi cũng bị hủy.
- **Ngoại lệ (SRS, QC-25)**: việc cấp cứu không được dừng vì nhật ký lỗi. Lần khám cấp cứu chạy với `audit.MayWait`: mọi dòng nhật ký của transaction đó, nếu không ghi được, nằm trong `pending_log_entries` kèm giờ xảy ra thật. Việc nền `audit.write_pending` ghi bù mỗi phút và báo một lần cho người có `audit_logs.view`. Việc cấp cứu mới (như cảnh báo triệu chứng) dùng cùng cách; mở lại lộ trình, mở khóa bài và xem hồ sơ thì không.

## ADR-15: Quy tắc cố định chọn bài tập, AI chỉ gợi ý trong đó
- **Quyết định**: `exercises/catalogue.go` xếp nhóm bài từ kết quả khám; mức khẩn cấp của cảnh báo cũng là danh sách cố định. AI tìm đoạn hướng dẫn cho tên bài tập; khi người bệnh đồng ý mục đích (5) thì AI còn chọn trong nhóm Phù hợp từ một gói đã lọc (spec 9.3), và hệ thống kiểm lại mọi thứ AI trả về. Bác sĩ chính ghi liều và duyệt.
- **Lý do**: Người bệnh có thể ngã hoặc đột quỵ lại. Quy tắc cố định đọc được, kiểm thử được và luôn cho cùng một kết quả, nên AI không quyết bài nào an toàn. Rời khỏi server chỉ có tên bài tập, và khi mục (5) là Có thì thêm gói đã lọc, không có gì chỉ ra người bệnh là ai.
- **Hệ quả**: Thêm bài tập là thêm quy tắc trong code, rồi phòng khám phải duyệt bài đó. Gói gửi đi là một kiểu riêng (`care.SuggestionRequest`): muốn gửi thêm gì phải thêm trường ở đó và sửa test liệt kê các trường được phép. Gói này chưa chắc là khử nhận dạng theo luật; trước khi dùng dữ liệu thật còn phải làm các điều kiện ở ADR-10.

## ADR-16: Ủy quyền trưởng khoa là cho mượn vai trò có thời hạn
- **Bối cảnh**: Không còn khái niệm một Trưởng khoa cố định (ADR-01), nhưng luật yêu cầu văn bản, điều kiện hành nghề và mốc 90 ngày khi người chịu trách nhiệm chuyên môn vắng.
- **Quyết định**: Bảng `head_delegations` cho mượn một vai trò; `rbac` đọc bảng này ở mỗi lần kiểm quyền thay vì tạo `account_roles` có `expires_at`. Quyền mượn không dùng để thay đổi quyền của ai (ADR-08). Người thứ hai duyệt yêu cầu của chính trưởng khoa theo ADR-12.
- **Hệ quả**: Không cần việc nền để bật hay tắt. Mỗi lần kiểm quyền thêm một truy vấn. Vai trò từng được ủy quyền không xóa được, để giữ bằng chứng.

## ADR-17: Gửi ra ngoài ứng dụng bằng email, không dùng SMS
- **Bối cảnh**: SRS yêu cầu gửi mã ký và thông báo tới điện thoại qua SMS, nhưng chưa có nhà cung cấp SMS (QC-44). Email đã có sẵn cho mã xác minh.
- **Quyết định**: Nhóm chọn email cho cả mã ký và thông báo; SRS sẽ được sửa theo. Bảng `notifications` là hàng đợi (`emailed_at`), nên email chỉ đi sau khi transaction đã lưu và gửi lại được khi lỗi. Mã ký gửi ngay trong request để nhân viên biết có gửi được không.
- **Hệ quả**: Người ký phải có tài khoản với email đã xác minh, nếu không thì ký giấy; người không dùng ứng dụng vẫn được gọi điện. Số lần sai của mã được đếm ngoài transaction, vì mã sai làm transaction đó bị hủy. Email đi qua Resend nên chỉ chứa tiêu đề thông báo.

## ADR-18: Khóa nhân viên là tắt quyền, không chặn đăng nhập
- **Bối cảnh**: Nhân viên nghỉ việc phải mất quyền ngay, nhưng họ có thể cũng là người bệnh hoặc người nhà. ADR-01 đã bỏ việc tách phiên `work`/`personal`, còn trạng thái `suspended` chặn cả đăng nhập.
- **Quyết định**: Cột `accounts.work_locked_at`, `rbac` đọc ở mỗi lần kiểm quyền. `care.WorksHere` là chỗ duy nhất quyết ai còn được chọn, xếp ca, đặt lịch.
- **Hệ quả**: Vai trò không bị gỡ nên mở khóa là như cũ. Người khóa không cần đang có các quyền bị khóa (khác ADR-08), vì Quản trị phải khóa được bác sĩ. Người bị khóa vẫn nhận thông báo về người bệnh cũ (không có tên hay kết quả khám) cho tới khi bàn giao xong.

## ADR-19: Đăng ký hành nghề là các phiên bản chỉ thêm
- **Bối cảnh**: Đổi giờ hoặc phạm vi hành nghề phải báo Sở Y tế, và phòng khám phải chứng minh được mỗi thời điểm đã đăng ký gì.
- **Quyết định**: Mỗi thay đổi là một dòng mới trong `practice_registrations`; chỉ `completed_on` được ghi sau. Giờ hành nghề là một cột JSON, vì luôn đọc và lưu cùng phiên bản. Hai ngày của giấy phép được chép sang `doctors` trong cùng transaction, để điều kiện ủy quyền (ADR-16) không đổi.
- **Hệ quả**: Sửa lỗi gõ cũng thành phiên bản mới và phải hoàn tất lại. Bác sĩ đã có trước đây giữ hai ngày cũ cho tới khi được nhập đăng ký. Bản mới chờ hoàn tất không làm mất hiệu lực của bản hoàn tất trước đó, vì nếu không mỗi lần sửa sẽ khiến nhân viên không nhận được việc.

## ADR-20: Tài khoản do phòng khám tạo hoặc có mã mời, không đăng ký tự do
- **Bối cảnh**: Yêu cầu cũ đăng nhập bằng số điện thoại và SMS, còn code cho bất kỳ ai đăng ký bằng email.
- **Quyết định**: Giữ đăng nhập bằng email (ADR-17). Lễ tân tạo tài khoản cho người bệnh, Quản trị tạo cho nhân viên; chỉ người nhà tự đăng ký, với mã mời của người bệnh. Quên mật khẩu: người bệnh, người nhà dùng OTP; nhân viên phải nhờ Quản trị gửi đường dẫn, để ai chiếm được hộp thư của nhân viên cũng không tự lấy được tài khoản.
- **Hệ quả**: Lễ tân gõ sai email thì đường dẫn đến tay người khác, nên giao diện nhắc đọc lại email. Không gửi được email thì không tạo được tài khoản. Trang quên mật khẩu trả lời giống nhau cho mọi email, nên nhân viên chỉ biết qua lời nhắc trên trang.

## ADR-21: Đổi email đăng nhập cần cả email mới và mật khẩu hiện tại
- **Bối cảnh**: Lễ tân và Quản trị đổi email giúp người khác. Ai đổi được email của người khác sang địa chỉ của mình thì đặt lại được mật khẩu và có luôn các quyền của người đó, kể cả bệnh án mà Quản trị không được đọc (ADR-08).
- **Quyết định**: Email chỉ đổi khi người mở đường dẫn ở hộp thư mới nhập đúng mật khẩu hiện tại. Email cũ được báo ngay khi có yêu cầu.
- **Hệ quả**: Gõ sai email hoặc nhân viên lạm quyền đều không chiếm được tài khoản. Đổi lại, người vừa mất hộp thư cũ vừa quên mật khẩu chưa tự lấy lại được tài khoản.
