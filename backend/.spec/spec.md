# Đặc tả Backend PreludeHealth (Go — Permission-Based Auth)

Tài liệu này là đặc tả chuẩn cho `backend/` sau khi chuyển hoàn toàn sang **Permission-Based Auth System (RBAC + PBAC động)** trên nền tảng Go (Huma v2 + `net/http` + Ent + Goose + Grafana AI SDK).

## 1. Kiến trúc tổng thể (Agent-First Vertical Slice)

- **HTTP & OpenAPI 3.1**: Huma v2 (`humago` trên Go stdlib `net/http.ServeMux`). TypeScript client SDK được sinh trực tiếp từ `go run ./cmd/openapi`.
- **ORM & Migration**: Ent (`ent/schema/`) + SQL migrations có phiên bản (`ent/migrate/migrations/`), sinh từ schema bằng `go run ./cmd/migration <tên>` và chạy bằng Goose nhúng trong binary (`server -migrate`).
- **Cấu trúc mã nguồn**: Vertical Slice Architecture (`internal/platform/` tối giản + `internal/features/<slice>/` colocate endpoint, logic, DTO và test).
- **AI**: Gọi Claude qua Messages API của Anthropic trên Vercel AI Gateway: Grafana AI SDK cho chat (tương thích `@ai-sdk/react`), Anthropic SDK cho đọc PDF theo lô. Anthropic không có embedding nên vector gọi `/v1/embeddings` của gateway bằng `net/http`.

## 2. Hệ thống xác thực (Authentication)

### 2.1 Tài khoản & Mật khẩu
- Bảng: `accounts`, `refresh_tokens`, `verification_codes`, `caregiver_invitations`.
- Đăng nhập bằng `email` + `password` (chỉ dùng email, không dùng số điện thoại).
- Mật khẩu băm bằng **Argon2id** (PHC format, salt ngẫu nhiên 16 byte mỗi tài khoản). Không giữ fallback legacy bcrypt.
- Sai mật khẩu nhiều lần liên tiếp: tạm khóa đăng nhập (`locked_until`), rồi đếm lại từ đầu. Số lần và số phút lấy từ thiết lập `login_failures_max` (mặc định 5) và `login_lock_minutes` (mặc định 15). Phản hồi lỗi đăng nhập luôn chung một thông điệp (`401 Invalid credentials`) để không lộ tài khoản tồn tại.
- Đăng ký, đăng nhập, nhập OTP và gửi lại OTP bị giới hạn số lần mỗi phút **theo email**, không theo IP.
- Không có Google OAuth.

### 2.2 Phiên đăng nhập (Stateless Access JWT + Rotating Refresh Session)
- `POST /api/auth/register`: chỉ dành cho người nhà có mã mời (2.8). Tạo tài khoản với đủ hồ sơ (họ tên, `biological_sex`, `date_of_birth`), `email`, `password`, `invitation_code` và `accepts_terms`, gửi mã OTP xác thực qua email, cấp phiên đăng nhập.
- `POST /api/auth/session`: đăng nhập, tạo bản ghi `refresh_tokens` (lưu SHA-256 hash), trả Access JWT (HS256, mặc định 15 phút) + HttpOnly cookie `prelude_session`.
- `POST /api/auth/session/tokens`: xoay vòng refresh token: thay hash của token ngay trên bản ghi phiên, token cũ chỉ còn dùng được 30 giây (để tải lại trang giữa lúc làm mới không bị đăng xuất), `expires_at` gốc giữ nguyên để không kéo dài vô hạn, và ID phiên không đổi để access token ở các tab khác vẫn còn hiệu lực.
- `DELETE /api/auth/session`: thu hồi refresh token và xóa cookie.
- `GET /api/auth/me`: trả thông tin tài khoản hiện tại.
- Thời hạn phiên lấy từ thiết lập: nhân viên (tài khoản có vai trò hoặc quyền riêng, kể cả `SUPER_ADMINS`) `staff_session_hours` (mặc định 12 giờ), còn lại `client_session_days` (mặc định 30 ngày), tính từ lúc đăng nhập. Mỗi lần xoay vòng xét lại, nên người vừa thành nhân viên bị rút ngắn, không bao giờ được kéo dài. Prelude Studio cũng theo thời hạn này.
- Khóa khi không thao tác (chỉ nhân viên, `staff_idle_minutes`, mặc định 15 phút): quá thời gian thì API trả `403` với `code: session_locked` cho mọi yêu cầu, trừ `GET /api/auth/me`, xoay vòng, đăng xuất và `POST /api/auth/session/unlock` (nhập lại mật khẩu). `refresh_tokens.last_active_at` ghi lần thao tác cuối, tối đa 30 giây một lần; yêu cầu có `X-Background` do trang tự gửi không được tính. Trang web che màn hình cùng lúc và giữ nguyên nội dung đang nhập. Phiên Prelude Studio không khóa, vì ở đó không có chỗ nhập lại mật khẩu.
- `GET /api/auth/idle-lock`: số phút trước khi khóa, `null` nếu không phải nhân viên. Trang web gọi mỗi phút, nên cũng là tín hiệu còn người đang đọc.
- Middleware `RequireAuth` kiểm tra Access JWT, đồng thời kiểm tra phiên trong `refresh_tokens` chưa bị thu hồi và tài khoản không bị `suspended` (thu hồi phiên hoặc khóa tài khoản có hiệu lực ngay lập tức).

### 2.3 Đăng nhập Prelude Studio (authorization code + PKCE, RFC 8252)
- `POST /api/auth/studio/authorizations`: người đang đăng nhập trên web và có `guidelines.view` duyệt Studio, nhận mã dùng một lần có hạn 1 phút (`studio_authorizations`, chỉ lưu SHA-256 hash).
- `POST /api/auth/studio/session`: đổi mã và `code_verifier` lấy phiên. Mã bị hủy ngay ở lần thử đầu tiên, kể cả khi verifier sai.
- `POST /api/auth/studio/refresh`, `POST /api/auth/studio/logout`: như phiên web, nhưng refresh token nằm trong body JSON vì Studio không có cookie.

### 2.4 Xác thực Email bằng OTP
- `POST /api/auth/verify-email`: xác thực mã OTP 6 chữ số (lưu SHA-256 hash trong `verification_codes`, hạn mặc định 5 phút, tối đa 3 lần nhập sai), đánh dấu `email_verified_at`.
- `POST /api/auth/verify-email/resend`: gửi lại mã OTP (có rate-limit), vô hiệu hóa mã cũ chưa dùng.
- Gửi mail qua `platform/mailer` (Resend API qua `net/http` ở production, log ra `slog` ở local). Không bao giờ log mã OTP ở production.

### 2.5 Tài khoản do phòng khám tạo
- Nhân viên: `POST /api/accounts` (`accounts.update`), Quản trị nhập họ tên và email. Người bệnh, người đại diện: lễ tân ghi `account_email` trong hồ sơ; email chưa có tài khoản thì tài khoản được tạo luôn.
- Tài khoản mới chưa có mật khẩu dùng được. Chủ tài khoản nhận email có đường dẫn `WEB_URL/activate#<mã>` (người bệnh, người nhà: `/activate?for=patient#<mã>`) để tự đặt mật khẩu. Gửi email lỗi thì không lưu gì (`502`). Production chưa đặt `WEB_URL` thì trả `503`.
- `POST /api/auth/activation`: đặt mật khẩu và xác minh email cùng lúc. Mã dùng một lần, trong 24 giờ, chỉ lưu SHA-256 hash (`verification_codes`, mục đích `account_activation` hoặc `password_link`), nằm sau dấu `#` nên không vào nhật ký máy chủ. Mã đã dùng, hết hạn hoặc bị thay thì từ chối.
- Gửi lại đường dẫn, đường dẫn cũ hết hiệu lực: `POST /api/accounts/{account}/password-links` (Quản trị, cho nhân viên), `POST /api/patients/{id}/password-links` và `POST /api/representatives/{id}/password-links` (lễ tân, `patients.update`; chưa có tài khoản thì `no_account`, tài khoản nhân viên thì `staff_account`). Đã kích hoạt rồi thì đường dẫn dùng để đặt lại mật khẩu (`/activate?for=reset#<mã>`). Người gửi không bao giờ thấy mã.
- `PATCH /api/accounts/{account}` (`accounts.update`): sửa họ tên. Tài khoản đã được gán vai trò thì không tự đổi họ tên được (`409` ở `PATCH /api/profile`).
- Khóa phần làm việc: `PUT`, `DELETE /api/accounts/{account}/work-lock` (`accounts.update`), xem 3.5. Không khóa được chính mình và `SUPER_ADMINS`.

### 2.6 Quên và đổi mật khẩu
- Người bệnh, người nhà quên mật khẩu: `POST /api/auth/password-resets` gửi OTP qua email (tối đa 5 lần mỗi giờ cho một email), rồi `POST /api/auth/password-resets/confirmation` với email, mã và mật khẩu mới. Bước đầu luôn trả `204` và gửi email ở nền, để không lộ email nào có tài khoản.
- Nhân viên không dùng OTP: Quản trị gửi đường dẫn (2.5). Riêng `SUPER_ADMINS` dùng OTP, vì không có ai trên họ.
- `PUT /api/auth/password`: người đang đăng nhập đổi mật khẩu, phải nhập đúng mật khẩu hiện tại.
- Đặt mật khẩu theo cách nào cũng thu hồi mọi phiên, bỏ tạm khóa đăng nhập, hủy các mã còn lại và ghi nhật ký.

### 2.7 Đổi email đăng nhập
- `POST /api/accounts/{account}/email-changes` (Quản trị), `POST /api/patients/{id}/email-changes` và `POST /api/representatives/{id}/email-changes` (lễ tân, `patients.update`; `no_account`, `staff_account` như 2.5), sau khi kiểm giấy tờ. Không đổi được email của `SUPER_ADMINS`.
- Email mới nhận đường dẫn `WEB_URL/confirm-email#<mã>` (một lần, 24 giờ), email cũ nhận lời báo. `POST /api/auth/email-changes/confirmation` cần mã và mật khẩu hiện tại; đến lúc đó mới đổi, và mọi mã đã gửi trước đó hết hiệu lực. Phiên đang đăng nhập được giữ.
- Tài khoản chưa kích hoạt thì đổi ngay và gửi lại đường dẫn kích hoạt, đường dẫn cũ hết hiệu lực.
- Người vừa mất hộp thư cũ vừa quên mật khẩu chưa có cách nào để đổi.

### 2.8 Mã mời người nhà
- `POST /api/caregiver-invitations`: người đang quyết định về dữ liệu của người bệnh (`may_consent_to_data`) tạo mã. Mỗi mã cho một người, trong 48 giờ, tối đa 5 mã còn mở (`too_many_invitations`); chỉ lưu hash nên mã chỉ hiện một lần.
- Mã chỉ cho phép đăng ký. Xem hồ sơ người bệnh là phần chia sẻ, chưa xây dựng (BE-37).
- Email trong `SUPER_ADMINS` đăng ký không cần mã, để có người quản trị đầu tiên.

### 2.9 Điều khoản sử dụng
- Người bệnh, người nhà phải đồng ý khi kích hoạt hoặc đăng ký; lưu `terms_version`, `terms_accepted_at`. Nhân viên không bị hỏi.
- Mỗi phiên bản là một dòng của `terms_versions`, không sửa và không xóa. Bản đang áp dụng là số lớn nhất đã đến `effective_on`. Bản 1 là bản tạm, có sẵn trong migration.
- `GET /api/terms`: ai cũng đọc được mọi phiên bản khi chưa đăng nhập.
- `POST /api/terms` (`clinic.settings.manage`): toàn văn, nội dung thay đổi và ngày áp dụng, cách hôm nay ít nhất `terms_notice_days` ngày (chưa lưu thông số này thì `setting_missing`) và không sớm hơn bản trước. Mọi tài khoản không phải nhân viên được báo ngay trong ứng dụng, chưa đọc thì có email (dự án dùng email thay SMS). Công bố bản khác cùng ngày để thay một bản sắp áp dụng bị sai.
- Từ ngày áp dụng, ai không phải nhân viên và chưa đồng ý bản đó, kể cả tài khoản có từ trước khi hỏi điều khoản, nhận `403` với `code: terms_not_accepted` ở mọi API, trừ `/api/auth/*` và `/api/terms*`. `GET /api/terms/acceptance` trả bản cần đồng ý, `PUT` ghi lại đồng ý (`terms_changed` nếu không phải bản đang áp dụng). Việc khám và điều trị không đổi.
- Đồng ý điều khoản không thay cho đồng ý từng mục đích dùng dữ liệu (9.7). Thêm mục đích thì hỏi riêng ở đó.
- Nhật ký: `terms.published`, `terms.accepted`, đều có số phiên bản.

## 3. Hệ thống phân quyền (Pure Permission-Based Authorization)

### 3.1 Nguyên tắc cốt lõi
- **Không hardcode logic theo tên role** (không có built-in clinic role bắt buộc, không tách `work`/`personal` area, không hardcode quy tắc Trưởng khoa/ủy quyền vào tầng phân quyền).
- Mọi endpoint chỉ kiểm tra **permission node** (ví dụ `roles.view`, `accounts.permissions.manage`, `patients.records.view`, `audit_logs.view`, ...).
- Role chỉ là tập hợp động các permission node có trọng số (`weight`) và có thể kế thừa lẫn nhau (`role_parents`).

### 3.2 Mô hình dữ liệu phân quyền
- `roles`: `id`, `name` (unique), `label`, `description`, `weight` (int32). Role mặc định `account` (`weight = 0`) được áp dụng ngầm cho mọi tài khoản.
- `role_parents`: kế thừa role có **`context` (JSON scope)** và **`expires_at`**. Khi gắn parent role, hệ thống bắt buộc kiểm tra **chống vòng lặp (`would_create_cycle`)** và upsert theo `(role_id, parent_role_id, context)`.
- `account_roles`: gán role cho tài khoản có **`context` (JSON scope)** và **`expires_at`**.
- `permission_nodes`: gắn trực tiếp lên `account` hoặc `role`, gồm `node` (exact / `<module>.*` / `*`), `allowed` (true = grant, false = deny), `context` (JSON scope), `expires_at`. Upsert theo `(subject_type, subject_id, node, context)`.

### 3.3 Thuật toán giải quyền (Precedence)
Khi kiểm tra `(account, permission, checkScope, now)`:
1. Nếu `account.email` đã xác thực và nằm trong `SUPER_ADMINS` → cho phép toàn bộ permission.
2. Thu thập tất cả grant còn hiệu lực (`expires_at == nil || expires_at > now`) từ:
   - `permission_nodes` trực tiếp trên `account`.
   - `permission_nodes` của mọi role được gán cho `account` (và role mặc định `account`), duyệt BFS theo `role_parents` (giao `context` scope và lấy `min(expires_at)` dọc theo chuỗi kế thừa).
3. Lọc các grant có `scope.AppliesTo(checkScope)` và `pattern` phủ `permission`.
4. Xếp hạng ưu tiên theo thứ tự:
   1. Direct account grant > Role grant
   2. Trọng số role (`weight`) cao hơn
   3. Scope cụ thể hơn (`len(scope)` lớn hơn)
   4. Pattern cụ thể hơn (`exact` > wildcard sâu hơn > `*`)
   5. `deny` thắng `allow` khi mọi tiêu chí trên bằng nhau.
5. Không có grant nào khớp → **mặc định từ chối (`false`)**.

### 3.4 Quản trị phân quyền & Nhật ký
- **Chỉ được thay đổi quyền mình đang có**: thêm, xóa permission node, hoặc gán, gỡ, liên kết, đổi trọng số, xóa role đều yêu cầu người thực hiện có mọi quyền mà node hoặc role đó (kể cả role cha) cấp hay chặn. Nếu không, trả `403`. `SUPER_ADMINS` không bị giới hạn.
- `GET /api/permissions/catalog`: danh sách module, wildcard và định nghĩa permission.
- `GET /api/me/roles`: danh sách role và quyết định quyền hiệu lực của tài khoản hiện tại.
- `GET/POST /api/roles`, `GET/PATCH/DELETE /api/roles/{role}`, `POST/DELETE /api/roles/{role}/permissions`, `POST/DELETE /api/roles/{role}/parents`.
- `GET /api/accounts`, `GET/POST/DELETE /api/accounts/{account}/permissions`, `POST/DELETE /api/accounts/{account}/roles`.
- `GET /api/audit-logs`: đọc bảng `access_logs` (append-only, PostgreSQL trigger chặn `UPDATE`/`DELETE`/`TRUNCATE`). Mọi thao tác thay đổi dữ liệu và quyền phải ghi `access_logs` trong cùng DB transaction.

### 3.5 Khóa phần làm việc
- `accounts.work_locked_at`: tài khoản chỉ còn quyền của vai trò mặc định `account` và các lệnh chặn; mất quyền từ vai trò, quyền trực tiếp và quyền được ủy quyền, và không cho mượn vai trò được. Có hiệu lực ở request kế tiếp; vẫn đăng nhập và xem hồ sơ của chính mình. Mở khóa thì mọi thứ trở lại.
- Người bị khóa không còn được chọn làm bác sĩ, KTV, không xếp ca hay đặt lịch mới được, và không tính là đang trong ca (`care.WorksHere`). Người bệnh và lịch hẹn đã có giữ nguyên cho tới khi bàn giao; người duyệt đổi bác sĩ viết bàn giao thay.

### 3.6 Khóa tài khoản vi phạm
- Chỉ dùng cho người bệnh, người đại diện, người nhà; cần `accounts.update`. Nhân viên thì `staff_account`: phải khóa phần làm việc (3.5) trước. Khác với tạm khóa vì sai mật khẩu (2.1): tạm khóa tự mở và không dừng phiên đang chạy.
- `POST /api/accounts/{account}/violations` (`client_key`, `category`, `reason`, `evidence`): `terms` lần đầu thì nhắc trong ứng dụng, lần sau thì khóa; `unshared_data` (cố xem dữ liệu chưa được chia sẻ) và `others_account` (dùng tài khoản của người khác) thì khóa ngay. Lần khóa đã mở vì khiếu nại đúng không được tính. `GET` cùng đường dẫn trả các lần đã ghi, mới nhất trước.
- Khóa là `accounts.status = suspended`, mọi phiên bị thu hồi. Lý do và cách khiếu nại gửi qua email; gửi lỗi hoặc email chưa xác minh thì tài khoản vẫn bị khóa, `is_emailed` là `false` và phòng khám báo bằng giấy. Bằng chứng chỉ phòng khám xem được.
- Việc khám, tập, đồng ý và hồ sơ không đổi. Người quyết định bị khóa thì không tính là đã báo qua ứng dụng, nên lễ tân gọi điện; tài khoản bị khóa không nhận email thông báo.
- `PUT /api/accounts/{account}/violations/{id}/unlock` (`ground`: `complaint_upheld` hoặc `promised`, `note`): mở lại, phiên cũ không sống lại.
- Nhật ký: `account.warned`, `account.locked`, `account.unlocked`, không ghi lý do hay bằng chứng.

## 4. Hồ sơ & Avatar (Private S3 + Imgproxy)
- `PATCH /api/profile`: cập nhật thông tin cơ bản (`first_name`, `middle_name`, `last_name`, `biological_sex`, `date_of_birth`).
- `POST /api/profile/avatar-uploads`: cấp S3 presigned `PUT` URL (AWS SDK v2) tới bucket riêng (`prelude-private`) và `object_key` tạm.
- `PUT /api/profile/avatar`: xác nhận `object_key` thuộc tài khoản hiện tại và lưu `accounts.avatar_path`.
- `GET /api/profile/avatar`: gọi private Imgproxy (ký HMAC-SHA256, đàm phán `AVIF`/`WebP`/`JPEG` theo `Accept`), trả ảnh kèm `Cache-Control: private, no-store`. URL của Imgproxy không bao giờ lộ ra client.
- `DELETE /api/profile/avatar`: xóa `avatar_path`.

## 5. Trợ lý AI (`chat`)
- `POST /api/chat-messages`: cần quyền `guidelines.ask`, tối đa 10 câu mỗi phút cho mỗi tài khoản và 300 KB mỗi lần gửi. Trả lời dạng stream cho `useChat` của `@ai-sdk/react`.
- Ai được hỏi (SRS, BR-67-09, BR-67-10), xét bằng `care.Clinic.AskerOf` và `MayAskGenerally`:
  - Người gọi nói đang hỏi với tư cách nào bằng `as` (`work` hoặc `personal`, BR-107-13). Không nói thì là `personal` khi tài khoản là người bệnh, người quyết định thay hoặc người nhà đang liên kết và không có quyền nào khác `guidelines.ask`. Người như vậy không chọn `work` được, nên không né được việc xét đồng ý.
  - Nhân viên chỉ cần quyền. Người bệnh, người quyết định thay phải dùng ứng dụng và đồng ý mục đích hỏi đáp AI, kể cả câu hỏi chung; không thì `403`. Người nhà hỏi chung không cần đồng ý nào.
  - Hỏi về một người bệnh: người nhà cần người bệnh đồng ý hỏi đáp AI và chia sẻ, và đã mở nhóm `ask_ai`.
  - Không hỏi được vì lỗi (`Agrees` báo lỗi) thì coi là chưa đồng ý.
  - Tạm khác SRS: người bệnh và người nhà vẫn cần `guidelines.ask`, vì đoạn văn chưa có mức Cơ bản, Chuyên sâu (BR-67-13), mở ra là họ đọc được phần chuyên sâu. Bỏ điều kiện này khi lọc được mức.
- `GET /api/chat/availability?as=` cho mọi tài khoản đã đăng nhập: `may_ask`, lý do (`not_allowed`, `ai_off`, `not_agreed`) và những người bệnh mà tài khoản hỏi về được hay chưa (`not_agreed`, `not_shared`).
- Mô hình tự tìm trong các hướng dẫn đang có hiệu lực bằng tool `searchGuidelines` và trích dẫn mã đoạn, ví dụ `[k2f9c]`. Khi kết thúc, `messageMetadata.supported` cho biết câu trả lời có dẫn nguồn và chỉ dẫn những đoạn đã tìm thấy hay không.
- Server chỉ đọc phần chữ của người dùng và trợ lý, từ chối tin nhắn `system`, và không lưu hay ghi log hội thoại. Lỗi của nhà cung cấp không được gửi ra trình duyệt.
- Cổng gọi AI (SRS, QC-44): một mô hình chỉ được gọi khi có `AI_API_KEY` và phần trước dấu `/` trong tên của nó (không có dấu `/` thì cả tên) nằm trong `AI_APPROVED_PROVIDERS`. Danh sách trống thì không lời gọi AI nào đi ra: chat và tìm nguồn trả `503`, gợi ý lộ trình trả `409 ai_unavailable` (9.3), hướng dẫn không được tạo vector, PDF không được đọc; mọi việc làm tay chạy như thường. Chat cần cả mô hình chat và mô hình embedding được duyệt. Mỗi lời gọi ghi log nhà cung cấp và mô hình, không ghi nội dung, và không bật công cụ tìm trên mạng.

## 6. Thư viện hướng dẫn của Bộ Y tế (`guidelines`)
- Bảng: `guidelines`, `guideline_relations`, `guideline_files`, `guideline_revisions`, `guideline_blocks`, `guideline_block_edits`, `guideline_page_claims`. Quyền: `guidelines.view/import/edit/review/publish/archive/ask`.
- Số quyết định được chuẩn hóa (`Số: 3109 /qđ-byt` → `3109/QĐ-BYT`) và là duy nhất trong mỗi năm ban hành. Văn bản luôn ở dạng NFC. Ngày hiệu lực tính theo giờ Việt Nam.
- `GET/POST /api/guidelines`, `GET/PUT/DELETE /api/guidelines/{id}`: thư viện, kèm tình trạng hiệu lực và tiến độ bản nháp. Chỉ xóa được hướng dẫn chưa có bản nháp mở, chưa từng xuất bản và không bị hướng dẫn khác nhắc tới.
- `POST /api/guidelines/{id}/revisions` (multipart, PDF ≤ 64 MB): bắt đầu bản nháp. Mỗi hướng dẫn chỉ có một bản đang mở và một bản đang xuất bản. Gửi lại cùng `import_key` trả về bản nháp đã tạo.
- `/api/guideline-revisions/{id}`: mở, bỏ (`DELETE`), `/clones`, `/blocks` (đồng bộ bằng `updated_after`, thêm nguyên trang), `/blank-pages`, `/claims` (giữ trang 30 phút).
- `PATCH /api/guideline-blocks/{id}`: khóa lạc quan bằng `lock_version`; phiên bản cũ nhận `409` kèm `block` hiện tại. Sửa nội dung thì phải duyệt lại, và mọi lần sửa được lưu trong `guideline_block_edits`.
- `GET /api/guideline-files/{id}`: PDF gốc, lưu trong bucket riêng tại `guidelines/<sha256>.pdf`, chỉ trả qua backend.

### 6.1 Duyệt, xuất bản và tìm kiếm
- `GET .../outline`: mục lục, các đoạn trích và báo cáo kiểm tra, dựng bằng quy tắc cố định (`guidelines/outline`), cùng nội dung luôn cho cùng kết quả.
- `POST/DELETE .../submission` (gửi duyệt, rút lại), `POST .../change-requests` (trả lại kèm ghi chú), `POST/DELETE .../approval` (duyệt, mở lại), `POST/DELETE .../publication` (xuất bản nền, trả `202`; lưu trữ). Không gửi duyệt được khi thiếu trang, còn khối chưa duyệt hoặc có nội dung bị rơi mất khi cắt đoạn.
- `guideline_chunks` chỉ được tạo khi duyệt, không bao giờ sửa tay. `Publisher` chạy nền trong server, tạo vector rồi thay bản cũ trong một transaction. Trạng thái nằm trong database nên khởi động lại thì chạy tiếp. Đổi `EMBEDDINGS_MODEL` thì các bản đang xuất bản được tạo lại vector tự động.
- Tìm kiếm kết hợp vector (pgvector) và từ khóa theo cặp âm tiết, chỉ trong các hướng dẫn đang có hiệu lực. Câu hỏi có thể mô tả người bệnh nên không được ghi log hay lưu lại.

## 7. Đọc PDF thành Markdown trên web (`documents`)
- Bảng: `documents` (PDF, metadata, trạng thái `uploaded/processing/ready/failed`) và `document_pages` (Markdown của từng trang). Dùng quyền `guidelines.view` để xem và `guidelines.import` để tải lên, xử lý. Chưa nối với `guidelines`, chưa cắt đoạn và chưa đưa vào tìm kiếm.
- `POST /api/documents` (multipart, PDF ≤ 64 MB): lưu PDF và đọc metadata. Tải lại đúng file cũ trả về tài liệu đã có.
- `GET /api/documents`, `GET /api/documents/{id}`: metadata và số trang đã đọc. `GET .../pages`: Markdown. `GET .../file`: PDF gốc, lưu tại `documents/<sha256>.pdf` trong bucket riêng.
- `POST /api/documents/{id}/processing` với `{from, to}`: đọc nền các trang trong khoảng đó, bỏ qua trang đã đọc, trả `202`; đang đọc hoặc cả khoảng đã đọc xong thì trả `409`, chưa cấu hình mô hình thì trả `503`. Các trang được gửi theo lô nên có thể mất tới 24 giờ. `ready` nghĩa là khoảng vừa yêu cầu đã đọc xong, không nhất thiết cả PDF; có thể yêu cầu khoảng khác.

## 8. Thiết lập của phòng khám (`clinicsettings`)
- Bảng `clinic_settings`: mỗi lần đổi thêm một phiên bản, không sửa bản cũ. Danh sách thiết lập và khoảng giá trị nằm trong `platform/settings`.
- `GET /api/settings`, `PUT /api/settings/{key}`: thiết lập chuyên môn cần `clinic.clinical_settings.manage`, thiết lập kỹ thuật cần `clinic.settings.manage`. Đổi một giá trị đang có hiệu lực phải có lý do.
- Thông tin phòng khám (`clinic.go`): tên, giấy phép, phạm vi, điện thoại, điện thoại trực, tối đa 10 bệnh viện gần. `GET /api/clinic` cho mọi người đã đăng nhập, `PUT /api/clinic` cần `clinic.settings.manage`. Lưu cùng bảng với khóa `clinic_profile`; nội dung không đổi thì không thêm phiên bản. Điện thoại trực và bệnh viện gần hiện khi báo thấy không ổn.
- Ngưỡng huyết áp, mạch (`training_*`) không có giá trị gợi ý. Chưa nhập thì không ghi được buổi tập (`setting_missing`).
- Số chuyên môn không bao giờ có mặc định ngầm: chưa ai lưu thì việc cần đến nó trả `409` với `code: "setting_missing"` và `setting`.

## 9. Điều trị (`treatment`, `staffing`, `bookings`)

### 9.1 Quy tắc chung
- Quyền trên một người bệnh cần **cả permission lẫn quan hệ** (bác sĩ chính, bác sĩ khám thay khi người bệnh đang ở phòng khám, KTV). Mất một trong hai là mất quyền ngay. Người chỉ cần permission (ví dụ `patients.roadmaps.view_all`) và `SUPER_ADMINS` không cần quan hệ, nhưng mỗi lần xem hồ sơ được ghi `record.viewed`. Không ai dùng quyền nhân viên trên hồ sơ của chính mình.
- KTV chỉ được phân công lượng giá có quan hệ riêng (`assessing_therapist`): thấy chỉ định và buổi lượng giá của mình, báo được người bệnh không ổn, nhưng không mở được hồ sơ, lần khám, lộ trình, bàn giao của KTV điều trị và không gửi đề xuất.
- Người bệnh, người đại diện và người nhà không cần permission: người bệnh phải đồng ý dùng ứng dụng, người nhà phải được mở đúng nhóm thông tin.
- Truy cập bị từ chối được ghi `access.denied`. Quy tắc nghiệp vụ không cho phép thì trả `409` kèm `code`.
- `POST` tạo dữ liệu nhận `client_key`: gửi lại cùng khóa trả về cùng kết quả. `PUT` lặp lại không ghi thêm nhật ký hay thông báo.

### 9.2 Khám (`treatment`)
- `GET/POST /api/episodes/{id}/examinations`: mỗi lần lưu là một phiên bản mới. Bác sĩ chính, hoặc bác sĩ khám thay trong lượt khám đó, ghi được (`patients.visits.manage`). Có `visit_id` thì lượt khám đó chuyển sang `completed`. Đang chờ đánh giá khả năng tự quyết (9.7) thì chưa ghi được (`capacity_pending`), trừ khi cấp cứu.
- Mỗi tài khoản có dấu "chưa xem" riêng: `GET /api/episodes/{id}/examinations` trả `is_unseen` cho lần khám tài khoản gọi chưa mở, kể cả người vừa ghi. Mở trang chi tiết thì ứng dụng gọi `PUT /api/examinations/{id}/view` (ai xem được danh sách lần khám thì gọi được, gọi lại không thêm gì). Lần khám có trước khi có tính năng này (`is_view_tracked` sai) coi như đã xem.
- Là đột quỵ thì bắt buộc có giờ khởi phát, thể, bên liệt, giai đoạn lâm sàng và lý do chọn giai đoạn đó (`stage_reason`). Không phải đột quỵ thì không duyệt được lộ trình.
- Câu hỏi vận động và chống chỉ định nằm trong `factors` (`treatment/findings.go`); câu không gửi là chưa rõ, không bao giờ được đoán. Ba loại: về cả người bệnh (một `yes` hoặc `no`), theo vùng cơ thể (một `no`, hoặc mỗi vùng bị một `yes`), theo từng tay chân (mỗi chi một câu trả lời, chi không gửi là chưa rõ; `arm_bears_weight` chỉ hỏi hai tay). Chỉ `muscle_strength` trả lời `graded` kèm bậc 0-5; `heart_failure` có thể kèm độ 1-4. Mã đã dùng thì không đổi nghĩa, vì quy tắc bài tập (9.10) tra theo mã.
- Muốn chỉ định lượng giá ngay sau chẩn đoán thì bác sĩ chính lưu lần khám đầu với `is_diagnosis_only`: không bắt buộc các mục của đột quỵ, không hoàn tất lịch khám, và chỉ được khi đợt chưa có lần khám nào. Lần khám đầy đủ sau đó là phiên bản tiếp theo.
- Giai đoạn thời gian tính từ giờ khởi phát, theo ngày của phòng khám: siêu cấp dưới 24 giờ, rồi hồi phục sớm, muộn (từ đúng ngày tròn 3 tháng), mạn tính (từ đúng ngày tròn 6 tháng). Không rõ giờ (`onset_hour_unknown`) mà khởi phát hôm nay hoặc hôm qua thì vẫn là siêu cấp và cấp cứu, kèm `is_time_stage_uncertain`.
- Bác sĩ ghi đè được giai đoạn thời gian, luôn kèm lý do. Ghi đè không gỡ được cấp cứu, vì cấp cứu chỉ xét giờ khởi phát. Của bác sĩ khám thay chỉ là đề nghị (`time_stage_proposal`): `time_stage` luôn là giai đoạn đang có hiệu lực cho tới khi bác sĩ chính quyết định (`PUT /api/examinations/{id}/time-stage`).
- Giai đoạn lâm sàng do bác sĩ chính ghi là `confirmed`, bác sĩ khám thay ghi chỉ là `proposed` (`PUT /api/examinations/{id}/clinical-stage`).
- Giai đoạn đang có hiệu lực đổi thì lộ trình đang dùng thành cần xem lại, báo bác sĩ chính và KTV. Giai đoạn mới chỉ được đề nghị thì không đổi gì.
- Mục tiêu điều trị (`GET/POST /api/episodes/{id}/treatment-goals`, `treatment/goals.go`): mỗi lần lưu là một phiên bản của cả bộ, gồm mong muốn của người bệnh và 1-10 mục tiêu, mỗi mục có việc cần làm được, cách đo và ngày xem lại. Bản `confirmed` mới nhất có giá trị. Bác sĩ khám thay chỉ đề nghị, và phải làm trước khi lưu lần khám vì lưu xong thì hết quyền. Đặt mục tiêu không đụng tới lộ trình.
- Chỉ bác sĩ chính quyết định đủ điều kiện ngoại trú, kèm bệnh nền và thuốc đang dùng (danh sách rỗng nghĩa là không có, `null` hoặc toàn dòng trống bị từ chối). Quyết định còn hiệu lực qua các lần khám sau bỏ trống mục này, tới khi có cấp cứu hoặc nằm viện (`fitness_in_force`, `treatment/fitness.go`). Kết luận chưa đủ điều kiện thì lộ trình đang chạy tạm dừng, còn đợt điều trị vẫn mở tới khi nơi khác nhận người bệnh. Thiếu giấy ra viện thì phải ghi lý do, hoặc bị từ chối khi `discharge_paper_required` bật: khi đó cần nơi cấp, ngày cấp và ảnh chụp (9.13).
- Nghi đột quỵ mới hoặc khởi phát dưới 24 giờ là cấp cứu (`is_emergency`): vẫn lưu, nhưng không ghi được "đủ điều kiện ngoại trú", không duyệt được lộ trình và lộ trình đang chạy bị tạm dừng. Bác sĩ chính được báo gọi 113 dù ai khám và dù chưa có lộ trình (`treatment/emergencies.go`, nhật ký `examination.emergency_found`).
- Chuyển viện xong thì người đã ghi lần khám cấp cứu, kể cả bác sĩ khám thay đã hết quyền xem hồ sơ, hoặc bác sĩ chính ghi lại (`PUT /api/examinations/{id}/hospital-transfer`): đợt điều trị thành đang nằm viện (9.4). Chỉ được với lần khám mới nhất. Không tự gắn lúc lưu, vì người bệnh có thể từ chối chuyển viện.
- Nhật ký đang lỗi thì lần khám cấp cứu vẫn lưu, vẫn báo và vẫn dừng lộ trình; dòng nhật ký được ghi bù sau (ADR-14).
- Người bệnh đang nằm viện (9.4) vẫn đặt lịch và khám được. Bác sĩ chính khám lại và ghi đủ điều kiện ngoại trú thì hết trạng thái nằm viện.
- Lần khám mới làm bản nháp lộ trình thành `outdated` và xét lại bản đang dùng.
- `GET /api/episodes/{id}/scores` (`treatment/scores.go`): mọi điểm Barthel và FIM, từ lần khám và từ chỉ định lượng giá. Điểm theo chỉ định không gắn với lần khám nào, nên NIHSS, mRS và giai đoạn của lần khám giữ nguyên. Điểm đổi so với lần trước thì bản nháp lộ trình thành `outdated`; Barthel giảm từ `barthel_worsening_points` thì báo bác sĩ chính xét lại.

### 9.3 Lộ trình (`treatment`)
- Bác sĩ chính soạn bản nháp (`POST /api/episodes/{id}/roadmap-drafts`, sửa bằng `PUT /api/roadmap-versions/{id}/items`), mỗi đợt một bản nháp. Danh sách phiên bản đánh dấu `has_newer_examination` cho bản nháp hết hiệu lực vì có lần khám sau lần khám làm gốc của nó. Mỗi lần lưu có thay đổi là một phiên bản mới: câu trả lời mang mã của bản mới, bản trước thành `superseded` và giữ nguyên bài. Hạn nhắc vẫn tính từ lần soạn đầu (`waiting_since`). Bản nháp giữ mọi bài và nhóm của chúng lúc soạn (`exercise_groups`), chỉ trả cho bác sĩ chính; soạn xong thì báo bác sĩ chính. Quản trị hệ thống không xem, soạn hay duyệt được bản nháp, trừ khi chính họ đang điều trị người bệnh. `exercise-options` xếp nhóm bài theo lần khám mới nhất (9.10); chỉ dùng được bài `suitable` và `caution`. Liều do bác sĩ ghi, hệ thống không điền thay.
- Mỗi phiên bản có `name` tối đa 100 ký tự, chỉ nhân viên thấy, câu trả lời cho người bệnh, người quyết thay và người chăm sóc không có. Để trống khi soạn hoặc sửa thì máy chủ đặt `<yyyyMMddHHmmss>_LoTrinh_<TênBácSĩ>` theo giờ Việt Nam lúc soạn lần đầu, tên viết liền không dấu. Bỏ trường `name` khi sửa thì giữ tên cũ. Đổi tên là một phiên bản mới, duyệt rồi thì không đổi được. Phiên bản có trước không có tên.
- `exercise-options` cũng trả thứ tự gợi ý theo hướng dẫn (`step`; `has_order_basis` là false khi hướng dẫn không xếp bài đó) và phần đã viết trong bản nháp vừa hết hạn mà còn dùng được (`carried_items`). Soạn ngược thứ tự chỉ có cảnh báo (`order_warnings`), không chặn. Bài không kèm đoạn hướng dẫn nào có `is_doctor_added`; đoạn trích phải thuộc văn bản còn hiệu lực. Bài chưa có quy tắc thì bác sĩ phải ghi đã tự kiểm chống chỉ định (`is_self_checked`), thiếu thì không duyệt được (`self_check_missing`).
- Trước khi lập nháp, kể cả khi nhận đề xuất đổi bài (`treatment/draft_requirements.go`): lần khám mới nhất đủ mục bắt buộc (`examination_incomplete`), là đột quỵ và không khẩn cấp, được kết luận điều trị ngoại trú, giai đoạn lâm sàng đã xác nhận và không có đề nghị nào đang chờ (`stage_proposed`), đợt điều trị có ít nhất một điểm Barthel (`barthel_missing`, điểm cũ vẫn tính). `exercise-options` trả mọi mục còn thiếu trong `missing`; từ chối `409` mang mã của mục đầu tiên.
- Bài tập theo từng tay chân thì mỗi chi là một bài riêng (`body_region`), có liều, khóa và tên riêng ("Vận động có kháng trở, tay phải"). `exercise-options` trả mỗi chi một dòng. Khi lưu nháp, bài theo chi mà thiếu vùng, hoặc bài không theo chi mà có vùng, là `422`. Khám lại chỉ khóa chi có vấn đề; nhật ký `exercise.locked` ghi mã bài, vùng và mã mục khám, không ghi kết quả khám. Bản mới thêm một chi thì phải hỏi đồng ý điều trị lại.
- Đề nghị của KTV cũng ghi vùng (`changes[].body_region`); chỉ khi thêm bài mới được bỏ trống để bác sĩ chọn, và chưa chọn thì không duyệt được (`409 region_missing`). Bác sĩ nhận từng dòng bằng `accepted_changes`; `accepted_technique_ids` cũ vẫn dùng được, trừ khi một bài có nhiều vùng trong cùng đề nghị.
- `exercise-sources` tìm đoạn trong thư viện hướng dẫn cho từng bài. Chỉ tên bài được gửi ra ngoài, không gửi gì về người bệnh. Nội dung trích dẫn luôn chép từ thư viện, không lấy từ request. Chưa cấu hình AI thì trả `503`.
- AI gợi ý bản nháp (`POST /api/episodes/{id}/roadmap-suggestions`, `treatment/suggestions.go`, SRS BR-63-07 đến 63-10 và 63-17): cần quyền và quan hệ như soạn tay. Xét theo thứ tự: đủ điều kiện lập nháp; chưa có bản nháp mở; có bài nhóm Phù hợp (`no_suitable_exercise`); người bệnh đồng ý mục đích (5) `ai_suggestions` (`ai_not_agreed`: không trả lời, Không, hoặc không hỏi được đều là Không; chỉ xét mục đích này, hồ sơ RESTRICTED vẫn được; chỉ hỏi khi đã có bài để gửi); mô hình được phép gọi theo cổng ở mục 5 (`ai_unavailable`); có đoạn hướng dẫn còn hiệu lực (`no_usable_suggestion`). Đoạn của một bài là đoạn nguồn của bài và tối đa 2 đoạn tìm theo tên bài; bài không có đoạn nào thì không gửi.
- Chỉ gửi đi: giai đoạn lâm sàng, giai đoạn thời gian, thể đột quỵ, bên liệt; và với mỗi bài Phù hợp là số quy trình, tên, vùng, bước, các đoạn hướng dẫn đánh số trong gói. Không gửi tên, ngày sinh, tuổi, giới, địa chỉ, điện thoại, giấy tờ, mã trong hệ thống, ngày khởi phát, điểm số, chẩn đoán, mục tiêu, bệnh nền, thuốc, lý do, ghi chú, ảnh, video. Tuổi, giới, ngày khởi phát bị bỏ vì ghép lại vẫn có thể nhận ra người bệnh (BR-63-08), còn quy tắc cố định đã xét chúng trước đó.
- Trước khi gọi ghi `roadmap.ai_requested`, chỉ có tên nhà cung cấp và mô hình; không ghi được thì không gọi. Gọi ngoài transaction, tối đa 45 giây (SRS không ghi số); lỗi hoặc quá giờ là `ai_unavailable`. Hệ thống chỉ giữ bài có trong gói, mỗi bài một lần, có ít nhất một đoạn đã gửi cho đúng bài đó, tối đa 30 bài; thứ tự lấy từ hướng dẫn, không lấy từ AI. Phần bị bỏ lưu kèm lý do (`dropped_suggestions`: `not_offered`, `repeated`, `no_citation`, `too_many`); bài ngoài danh sách chỉ ghi "Bài ngoài danh sách", không lưu chữ do AI viết. Không còn bài nào thì `no_usable_suggestion`. AI không điền được liều, tần suất, tập ở nhà. Lời giải thích của AI cắt ở 500 ký tự.
- Khi lưu, mọi điều kiện được xét lại trong transaction: lần khám đã đổi, bài không còn Phù hợp hoặc đoạn hướng dẫn hết hiệu lực thì `examination_changed` và không lưu gì. Bản nháp có `source=ai`, bài có `origin=ai` và `ai_reason`. Server tự giữ hai trường này khi lưu lại bản nháp, và khi soạn bản mới từ bản nháp vừa hết hạn hoặc lộ trình đang dùng. `ai_reason` và `dropped_suggestions` chỉ trả cho bác sĩ chính. Gửi lại cùng `client_key` không gọi AI lần nữa. AI không chạy được vì bất cứ lý do gì thì vẫn soạn tay được.
- Chỉ bác sĩ chính duyệt bản nháp (`/api/roadmap-versions/{id}/decision`). Từ chối duyệt khi thiếu liều, bài không phù hợp, bài thận trọng thiếu ghi chú an toàn, nguồn trích dẫn hết hiệu lực hoặc nghi đột quỵ mới. Mỗi đợt có một bản đang dùng; bản cũ được lưu trữ.
- Lần khám mới xét lại các bài: bài không còn phù hợp bị khóa đến khi duyệt bản mới, và cấp cứu (9.2) thì lộ trình tạm dừng đến khi bác sĩ chính khám lại. Tạm dừng vì lý do gì cũng báo phía người bệnh; ứng dụng không báo được thì lễ tân gọi điện (`stop_exercising`), và cuộc gọi khép lại khi mở lại hoặc duyệt bản mới.
- Đồng ý điều trị: bản ghi mới nhất có giá trị. Bản mới chỉ phải hỏi lại khi thêm kỹ thuật hoặc thêm rủi ro.
- Ký bằng mã (`method=otp`): `POST /api/roadmap-versions/{id}/signing-codes` với `decision` gửi mã 6 số tới email đã xác minh của người đang quyết định (người bệnh hoặc người đại diện), cần quyền như ghi đồng ý, ghi nhật ký `treatment_consent.code_sent`. Đây là quyết định của nhóm thay cho tin nhắn SMS trong SRS. Người ký không có email như vậy, gồm người nhà ký tạm, thì `signer_has_no_email` và phải ký giấy. Một mã chỉ ký đúng quyết định và phiên bản lộ trình đã chọn, dùng một lần, hạn `EMAIL_OTP_TTL_MINUTES`, sai tối đa 3 lần, chỉ mã mới nhất có hiệu lực, cách nhau ít nhất một phút (`code_just_sent`). Người quyết định đổi thì mã cũ hết hiệu lực. Email không gửi được thì không lưu mã nào.
- Khi phòng khám quyết (9.7), chỉ người có `patients.treatment_consents.decide` tự quyết trong ứng dụng (`PUT /api/roadmap-versions/{id}/clinic-consent`, `method=in_app`): bắt buộc lý do, người gọi được lưu làm người quyết, kèm được bản chụp nguyện vọng đã ghi trước, và không ai quyết cho chính mình. Đã từ chối một bản thì bản viết lại được duyệt sau đó vẫn phải hỏi lại, kể cả khi cùng bài tập. Gửi lại đúng quyết định cũ không thêm bản ghi, kể cả khi file nguyện vọng đã được dùng. Ghi tại quầy hoặc bằng mã thì bị từ chối (`needs_clinic_decision`). Duyệt lộ trình thì báo người có quyền này. Phòng khám trở thành người quyết sau khi đã duyệt (đánh giá mới, người đại diện hết vai trò) mà bản đó chưa có đồng ý còn hiệu lực thì cũng báo. Mỗi bản chỉ báo một lần; `GET /api/waiting-clinic-consents` liệt kê các bản đang chờ; đã trả lời, kể cả từ chối, thì không còn chờ. Khi người quyết đã từ chối hoặc rút đồng ý với bản đang dùng, `GET /api/episodes/{id}/roadmap` trả `clinic_refusal` gồm quyết định và thời điểm, lý do chỉ cho bác sĩ chính và người có `patients.roadmaps.view_all`. Trên trang chủ, nút đồng ý chỉ bật khi bài tập của lộ trình đã hiện ra, vì không ai đồng ý với bài mình chưa xem.
- `GET /api/me/waiting-decisions` (`patients.roadmaps.approve`): bản nháp lộ trình, giai đoạn lâm sàng và giai đoạn thời gian do bác sĩ khám thay đề nghị, đang chờ chính bác sĩ chính quyết định.
- KTV đề xuất đổi giai đoạn hoặc đổi bài; bác sĩ chính quyết định. Nhận đề xuất đổi bài chỉ tạo bản nháp.

### 9.4 Nhân sự (`staffing`)
- Bác sĩ chính chỉ định tập (`/api/therapy-orders`); người xếp KTV là lễ tân hoặc bác sĩ chính theo thiết lập `therapist_assigned_by` (danh sách chỉ định trả về trong `assigned_by`). Đổi KTV hay bác sĩ chính phải có ghi chú bàn giao trước.
- Khi `therapist_assigned_by` là `receptionist`, bác sĩ chính gửi yêu cầu đổi KTV vì lý do chuyên môn bằng `PUT /api/therapy-orders/{id}/therapist-change-request` (chỉ với chỉ định đang có KTV, đợt điều trị đang hoạt động; gửi lại cùng lý do không ghi nhật ký hay báo lại, lý do khác thì ghi đè và báo người có `appointments.staff.assign` bằng `therapist.change_requested`, không kèm tên người bệnh hay lý do). Yêu cầu thuộc về phân công và kết thúc khi phân công kết thúc (đổi KTV, đóng đợt, hoặc chỉ định kết thúc mà KTV không còn chỉ định khác cùng loại và chuyên môn); `therapist_change_request` chỉ trả cho bác sĩ chính và (khi `therapist_assigned_by` là `receptionist`) người có `appointments.staff.assign`, người khác nhận `null`.
- KTV nhận được chỉ định khi có đúng chuyên môn và còn khung giờ trống trong ca. Chỉ định lượng giá nhận thêm KTV đang trong ca dù đã kín chỗ (`is_working_now`), để chấm ngay khi người bệnh đang ở phòng khám.
- Lượng giá (`staffing/assessments.go`): `GET /api/therapy-orders/{id}/assessment` cho KTV được phân công xem chẩn đoán và chỉ định, không gì khác. `POST` lưu Barthel (0-100, bước 5) và FIM nếu có (18-126); KTV được phân công cần `patients.therapy_sessions.record`, bác sĩ chính hoặc khám thay cần `patients.visits.manage`, kể cả khi chưa có KTV. `SUPER_ADMINS` chỉ xem. Chưa có lần khám hoặc không phải chỉ định lượng giá thì trả `assessment_not_ordered`.
- Lưu điểm khép mọi thứ trong một transaction: chỉ định `completed`, buổi đang mở thành `recorded`, buổi còn đặt bị hủy, phân công kết thúc (trừ khi KTV còn chỉ định lượng giá khác cùng chuyên môn), bác sĩ chính được báo. KTV hết quyền ngay, nên gửi lại cùng `client_key` được trả lời trước khi xét quyền (`care.Replayed`) và không kèm chẩn đoán. Điểm đã lưu không sửa được; cần chấm lại thì ra chỉ định mới.
- Đổi bác sĩ chính cần người có `patients.doctor_changes.decide` duyệt. Người liên quan đến yêu cầu không được tự duyệt, trừ khi không còn ai khác có quyền; khi đó phải ghi lý do và nhật ký có `doctor_change.decided_by_involved`.
- Đóng đợt điều trị (`PUT /api/episodes/{id}/closure`, bác sĩ chính, luôn kèm tóm tắt): mọi lịch còn lại bị hủy, chỉ định, đề xuất và việc gọi điện khép lại, lộ trình được lưu trữ, và người điều trị hết quyền ngay.
  - Đóng ngay: `completed`, `transferred`, `out_of_scope`, `deceased`, `patient_stopped` khi người bệnh đã ký cam kết, và `condition_changed` (mở luôn đợt mới với cùng bác sĩ). Người bệnh đã mất thì không báo hay gọi cho gia đình.
  - `lost_contact` cần lễ tân đã gọi không được vào `contact_attempts_min` ngày khác nhau trong `contact_attempts_window_days` (`not_phoned_enough`). Lịch bị hủy ngay, hết `close_notice_days` thì người có `patients.closures.decide` duyệt. `patient_stopped` chưa ký cam kết cũng vậy, với `stop_commitment_days`.
  - `doctor_stopped`: duyệt trước, rồi báo trước `discontinuation_notice_days`, rồi bác sĩ chính gửi lại để đóng.
  - Người duyệt không phải bác sĩ chính, trừ khi không còn ai khác có quyền (`episode_closure.decided_by_doctor`). Người bệnh quay lại thì bác sĩ chính hoặc lễ tân rút yêu cầu (`DELETE`). Trong lúc chờ không đặt được lịch mới (`closing`).
  - Đang có cảnh báo mở thì chưa đóng được (`alert_open`), trừ khi người bệnh đã mất hoặc đã chuyển viện.
- Nằm viện (`PUT /api/episodes/{id}/hospital-stay`, bác sĩ chính): hủy lịch và ngừng tập đến lần khám lại (9.2).

### 9.5 Lịch hẹn (`bookings`)
- Lượt khám và buổi tập chiếm chỗ trong ca đã xác nhận. Người bệnh tự đổi được trong `follow_up_tolerance_days` và trước `late_change_hours`; quá giờ đó thì lễ tân làm, còn xa hơn số ngày đó thì chỉ bác sĩ chính dời. Giờ cũ luôn được giữ lại.
- `GET /api/therapy-sessions?from&to`: lễ tân thấy mọi buổi tập, KTV chỉ thấy buổi của người bệnh mình đang phụ trách hoặc tập thay; KTV chỉ lượng giá thì chỉ thấy buổi lượng giá của mình.
- Lễ tân đặt buổi tập (`POST /api/therapy-sessions`) vào ca của KTV đang phụ trách, không quá số buổi được chỉ định, và ghi nhận người bệnh đã đến (`/check-in`).
- Khi đóng ca của bác sĩ khám thay, lựa chọn ngày của lịch bị ảnh hưởng được xóa. Gửi lại lựa chọn giữ ngày (`keep_day`) trả `wrong_state` cho đến khi có phân công khám thay mới.
- Lịch theo tuần chờ đến khi có ca; server kiểm tra mỗi giờ và báo trước `follow_up_plan_alert_days` nếu vẫn chưa có.
- Người bệnh không đến: khi hết giờ hẹn, lễ tân ghi vắng (`/absence`), và có việc gọi điện để tìm giờ mới. Buổi vắng không tính vào số buổi được chỉ định.
- Khi người bệnh hủy hoặc vắng đủ `missed_sessions_limit` buổi tập liên tiếp cùng loại, báo bác sĩ chính (`session.cancelled_repeatedly` khi hủy, `session.missed_repeatedly` khi vắng) và giao lễ tân gọi hỏi lý do (`ask_why_cancelled` theo đợt điều trị). Buổi hủy và buổi vắng ngắt chuỗi của nhau. Buổi do phòng khám hủy, dời hoặc dừng tập không tính và không ngắt chuỗi.
- Mỗi cuộc gọi có kết quả (`outcome`). Không ai nghe hoặc sai số thì việc gọi trở lại danh sách; gọi đủ số lần, người bệnh muốn dừng hoặc đang nằm viện thì báo bác sĩ chính.
- Mọi hạn theo ngày làm việc đếm ở một chỗ (`platform/care/deadlines.go`), theo lịch nghỉ `care.Ports.DaysOff` và ngày ở Việt Nam, bắt đầu từ ngày hôm sau. Có ba cách: ngày làm việc (`AfterWorkingDays`, mở nửa buổi vẫn là ngày làm việc), ngày liên tục (`AfterDays`, ngày cuối trúng ngày nghỉ thì dời tới ngày làm việc kế tiếp), và loại hạn: hạn luật định chỉ bỏ ngày nghỉ hằng tuần và ngày lễ theo luật, hạn của phòng khám bỏ thêm ngày phòng khám tự nghỉ. Hạn đã lưu không đổi khi lịch nghỉ đổi. Hạn tính bằng giờ (24, 72 giờ) đếm liên tục, không qua lịch nghỉ. Khi chưa nhập giờ mở cửa: hạn nội bộ của phòng khám bỏ thứ Bảy và Chủ nhật; hạn luật định không bỏ ngày nào trong tuần, nên không bao giờ muộn hơn hạn đúng. Lịch nghỉ hơn 366 ngày liên tiếp thì báo lỗi.
- Người bệnh không dùng ứng dụng thì mọi thông báo thành việc gọi điện của lễ tân (`/api/call-tasks`).
- Hết giờ mà chưa điểm danh thì máy chủ tự ghi `missed` (mỗi 5 phút), trừ khi người bệnh đang nằm viện. Lễ tân vẫn ghi vắng tay được.
- Kỹ thuật viên vắng hoặc buổi ngoài ca: lễ tân xếp người tập thay (`PUT /api/therapy-sessions/{id}/covering-therapist`) cùng kỹ năng, đang trong ca; người này chỉ có quyền khi buổi đã điểm danh.
- Chưa đặt ngưỡng huyết áp, mạch thì chỉ mở buổi đánh giá. Không tập vì ngoài ngưỡng thì báo bác sĩ chính. Cảnh báo khẩn cấp trả kèm `guidance` gọi 113.
- Sửa kết quả buổi tập (`POST /api/therapy-sessions/{id}/record-versions`, kèm lý do) tạo phiên bản mới; bản cũ giữ nguyên và xem được ở `GET` cùng đường dẫn.

### 9.6 Phần chưa xây dựng
`care.Ports` khai báo những gì điều trị cần từ các phần chưa có: đồng ý từng mục đích dùng dữ liệu. Khi chưa nối, việc cần đến chúng trả `503`. `internal/demo` có lịch nghỉ mẫu, chỉ bật khi `APP_ENV=local` và `DEMO_PARTS=days_off`. Người bệnh mở hồ sơ cho người nhà ở mục 16. `care.Ports.Caregivers` là hợp đồng cho phần sẽ lưu liên kết: `WhoMaySee` (ai được xem một nhóm của một người bệnh), `LinksOf` (một người nhà đang liên kết với ai, được mở những nhóm nào) và `LinkedTo` (mọi người nhà đang liên kết, chỉ dùng để báo cấp cứu). Nhóm là `schedule` (G1), `roadmap` (G2), `progress` (G3), `record` (G4), `ask_ai` (G5). `WhoMaySee` và nhóm của `LinksOf` phải đã trừ người bệnh không còn đồng ý chia sẻ (mục đích 3) và hồ sơ RESTRICTED; `LinkedTo` không xét nhóm và không xét mục đích. Chưa có liên kết thì trả rỗng trước khi hỏi `Agrees`. Trên máy lập trình, `DEMO_PARTS=caregivers` đọc liên kết từ `DEMO_CAREGIVER_LINKS`; không lưu gì. Chưa nối nhà cung cấp AI nào để gợi ý lộ trình: phần AI chỉ cần viết một `care.Suggester` (`platform/care/suggester.go`), `Model()` trả tên nhà cung cấp và mô hình, rỗng khi không dùng được; chưa nối thì `ai_unavailable`. Trên máy lập trình, `DEMO_PARTS=suggester` chọn bài đầu của mỗi bước mà không gọi mạng; nó vẫn qua cổng gọi AI, nên cần `AI_API_KEY` và `demo` trong `AI_APPROVED_PROVIDERS`. Chưa có hình ảnh hướng dẫn cho từng bài tập. So với SRS còn thiếu: phần ghi đồng ý riêng cho từng mục đích, hồ sơ tạm khi cấp cứu, theo dõi sau khi đóng đợt, hẹn ngày gọi lại khi nằm viện, phần nhập lịch nghỉ lễ và dùng ngoại tuyến.

### 9.7 Người bệnh (`patients`)
- `GET/POST /api/patients`, `GET/PUT /api/patients/{id}`: thông tin hành chính, cần `patients.view/create/update`. Người đang điều trị (có `patients.roadmaps.view`) chỉ thấy người bệnh của mình. Trùng họ tên, ngày sinh và số điện thoại thì từ chối (`patient_exists`).
- `GET /api/patients/{id}` trả thêm cho người có `patients.view`: `appointments` (lịch khám hoặc buổi tập gần nhất còn phía trước và lần đến gần nhất, bỏ lịch đã hủy và vắng mặt) cùng quan hệ và số điện thoại của người đại diện đang quyết định. Không có nội dung chuyên môn (BR-60-05).
- Lễ tân ghi việc đồng ý dùng ứng dụng (`app_agreed_at`) và có thể nối với tài khoản đã xác thực email, hoặc nhập email mới để tạo tài khoản (2.5). Chưa đồng ý hoặc chưa có tài khoản thì mọi thông báo thành việc gọi điện.
- Ai quyết định việc điều trị (`patients/decision_maker.go`, trả ở `decision_maker` của một người bệnh): xét theo tuổi, kết quả đánh giá và giấy tờ.
  - Dưới 18 tuổi: người đại diện theo pháp luật hoặc của tổ chức, rồi người nhà ký tạm (`contact_name`), rồi phòng khám. Người tự nguyện giúp (`contact_kind=volunteer`) chỉ để liên lạc.
  - Người lớn: tự quyết, trừ khi có quyết định của tòa hoặc giám hộ, hoặc bác sĩ đã đánh giá là không tự quyết được.
  - Đang chờ đánh giá (`is_capacity_pending`): lễ tân gắn cờ, có người nhà ký tạm mà chưa đánh giá lần nào, hoặc hồ sơ lập khi chưa đủ 18 mà chưa đánh giá từ sinh nhật 18. Giấy tờ của trẻ hết giá trị khi đủ 18.
  - Chỉ người bệnh tự quyết và người đại diện theo pháp luật có giấy tờ (không tính giấy ủy quyền) quyết được về dữ liệu (`may_consent_to_data`).
- Lễ tân chỉ gắn cờ (`PUT /api/patients/{id}/capacity-flag`). Bác sĩ chính, hoặc bác sĩ khám thay trong lượt đó, đánh giá (`POST .../capacity-assessments`): mỗi lần một dòng mới, kèm lý do. Tự quyết được thì người đại diện hết vai trò và lễ tân mời ký lại (`sign_again`); không thì lễ tân tìm người đại diện (`find_representative`).
- Người đại diện (`POST /api/patients/{id}/representatives`, `patients.update`): mỗi lúc một người. Mỗi loại cần đúng giấy (`patients/representative_papers.go`) và ảnh giấy tờ tùy thân; số giấy tờ không được lưu. Gửi `replaces_id` để đổi: người cũ còn hiệu lực tới khi người mới lưu xong, trong một bước. Gia đình hoặc tổ chức chỉ chọn được khi người bệnh không tự quyết. Kết thúc vai trò: `PUT /api/representatives/{id}/ending`.
- Trẻ em đến một mình vẫn đăng ký và khám được; lễ tân có việc tìm cha mẹ. Mới đồng ý dùng ứng dụng thì người đang quyết phải có `may_consent_to_data`; lựa chọn từ trước được giữ. Xóa tên người nhà ký tạm không thay cho việc đánh giá.
- `patients.remind_turned_18` chạy mỗi giờ: gắn cờ và báo một lần cho người vừa đủ 18.
- Phần khác hỏi trước khi dùng dữ liệu qua `care.Consents.Agrees` với năm mục đích: `app`, `chat`, `sharing`, `ai_suggestions`, `video`. Không trả lời là Không; trả Không hoặc lỗi thì không làm, và chỉ hỏi khi đã có việc để làm. `app` đọc `app_agreed_at`; bốn mục còn lại chưa ghi được nên trả `503`. Phần lưu bốn mục này (BE-12) chỉ cần thay `patients.Consents.Agrees`. Cho tới lúc đó, trên bản thật: người bệnh chưa hỏi được trợ lý dù có `guidelines.ask` (`not_agreed`), AI chưa gợi ý được bản nháp (`ai_not_agreed`), và người nhà chưa hỏi được về người bệnh. Nhân viên có quyền vẫn hỏi bình thường. Trên máy lập trình, `DEMO_PARTS=consents` trả Có cho mục nằm trong `DEMO_AGREED_PURPOSES` nếu người đang quyết có `may_consent_to_data`; không lưu gì.
- `POST /api/patients/{id}/episodes` (`appointments.staff.assign`): mở đợt điều trị với bác sĩ chính còn chỗ. Mỗi người bệnh có một đợt đang điều trị (`episode_open`), vì quyền tính theo người bệnh. `GET /api/doctors`: số người bệnh hiện có, số tối đa và có đang trong ca không.

### 9.8 Ca làm (`shifts`)
- `GET/POST /api/shifts`, `PUT/DELETE /api/shifts/{id}`, `PUT /api/shifts/confirmations`: thêm, đổi giờ, chốt và đóng ca cần `clinic.shifts.manage`. Ca mới là ca nháp. Ca nháp chỉ hiện cho người xếp ca và chính người cộng tác, không bao giờ được dùng để chọn người hay đặt lịch.
- Ca phải nằm trong giờ mở cửa của một buổi, trong giờ hành nghề đã đăng ký tại phòng khám (`outside_registered_hours`), và không chồng ca khác của cùng người (`shift_overlaps`). Các điều kiện này được kiểm tra lại khi chốt; ca nào không đạt thì vẫn là nháp, kèm lý do, và các ca khác vẫn được chốt.
- Bác sĩ, kỹ thuật viên cộng tác gửi giờ rảnh trước (`POST /api/me/availabilities`); ca của họ phải nằm trong giờ rảnh đó (`outside_availability`) và chính họ xác nhận không trùng giờ nơi khác (`PUT /api/me/shifts/{id}/no-conflict`) thì mới chốt được (`conflict_not_confirmed`). Đổi ca ra ngoài giờ cũ thì ca về nháp và phải xác nhận lại. Giờ rảnh đang có ca thì không rút được (`availability_used`).
- `GET /api/me/shifts`: ca của chính bác sĩ hoặc kỹ thuật viên; ca nháp chỉ hiện cho người cộng tác.
- Đổi giờ ca phải giữ được các lịch đã đặt và các lịch chủ ca đang làm thay (`shift_booked`).
- `GET /api/shifts/{id}/affected-bookings` cần `appointments.manage` hoặc `appointments.covers.assign`, xem được cả ca đã đóng. Danh sách theo giờ bắt đầu, bỏ lịch của chính người gọi với tư cách người bệnh, chỉ gồm lịch còn ở trạng thái `booked` và chưa hết giờ: lịch trong ca chưa có người thay, hoặc lịch của người khác mà chủ ca đang thay và bắt đầu trong ca. Gợi ý bác sĩ khám thay hoặc KTV đúng chuyên môn, đang làm tại phòng khám, đã đăng ký hành nghề vào ngày đó và có ca đã chốt vào giờ bắt đầu. Không gợi ý người phụ trách lịch, chủ ca hoặc chính người bệnh. Bác sĩ chính giữ nguyên.
- Nếu người bệnh đã đến cho lịch trong ca chưa có người thay hoặc lịch chủ ca đang làm thay, không đóng được ca (`shift_booked`). Nếu còn lịch bị ảnh hưởng, phải gửi `keep_bookings=true` mới đóng được ca. Lịch giữ nguyên giờ và trạng thái, mỗi lịch bị ảnh hưởng có việc gọi `rebook` cho lễ tân. Khi chủ ca đang khám hoặc tập thay, bỏ phân công thay và ghi nhật ký (`visit.cover_ended` hoặc `therapy_session.cover_ended`) cùng giao dịch với việc gọi. Lịch trở lại danh sách bị ảnh hưởng của ca gốc, kể cả khi ca gốc đã đóng. Đóng lại ca đã đóng trả `204`. Lịch trong ca đã đóng vẫn xem và xử lý được, ca không nhận lịch mới và khung vừa trống không chuyển sang danh sách chờ.
- Độ dài khung giờ và số người mỗi khung lấy từ `slot_minutes`, `slot_capacity` lúc chốt ca và lưu cùng ca, nên đổi thiết lập không làm lệch lịch đã đặt.
- `GET /api/free-slots?date&staff_id`: khung còn chỗ của một người, hoặc của mọi bác sĩ.
- Lịch của phòng khám: `opening_hours` (giờ mở cửa từng buổi trong tuần, sáng và chiều chia ở 12:00; buổi không có dòng là nghỉ) và `clinic_closures` (ngày nghỉ, cả ngày hoặc một buổi, loại `legal` là ngày lễ theo luật, `clinic` là phòng khám tự nghỉ). `GET /api/clinic-calendar?from&to` cho người xem được ca hoặc có `clinic.settings.manage`; `PUT /api/opening-hours`, `POST /api/clinic-closures` (tối đa 31 ngày một lần, từ hôm nay trở đi), `DELETE /api/clinic-closures/{id}` cần `clinic.settings.manage`.
- Ca mới phải nằm trong giờ mở cửa và không trúng ngày nghỉ (`clinic_closed`). Đổi giờ mở cửa không đụng tới ca đã xếp.
- Thêm ngày nghỉ đè lên ca đã xếp thì ca đóng (`cancelled_at`), mỗi lịch đã đặt thành một việc gọi `rebook` cho lễ tân. Không hủy lịch, không tìm người thay. Phân công khám hoặc tập thay của các lịch này cũng được bỏ như khi đóng từng ca. Ca dài hơn phần nghỉ thì đóng cả ca: lịch ngoài giờ nghỉ mà người thay vẫn còn ca thì giữ nguyên, lịch mà chủ ca đang thay cho người khác thì cũng thành việc gọi. Xóa ngày nghỉ không mở lại ca.
- Nhắc (`clinic_closures.remind`, mỗi giờ): trước năm mới `closure_calendar_reminder_days` ngày (mặc định 30) mà năm sau chưa có ngày nghỉ nào thì báo một lần cho người có `clinic.settings.manage`.

### 9.9 Gợi ý cấp quyền
Phòng khám tự tạo role; code không biết tên role nào.

| Công việc | Permission |
|---|---|
| Bác sĩ | `patients.roadmaps.view`, `patients.roadmaps.approve`, `patients.therapy_orders.manage`, `patients.proposals.decide`, `patients.visits.manage`, `patients.handovers.write`, `data_breaches.report`, `guidelines.ask` |
| KTV | `patients.roadmaps.view`, `patients.proposals.send`, `patients.therapy_sessions.record`, `patients.handovers.write`, `data_breaches.report`, `guidelines.ask` |
| Lễ tân | `patients.view`, `patients.create`, `patients.update`, `appointments.manage`, `appointments.staff.assign`, `patients.treatment_consents.record`, `data_breaches.report`, `complaints.receive`, `data_requests.receive` |
| Trưởng khoa | `patients.view`, `patients.roadmaps.view_all`, `patients.doctor_changes.decide`, `patients.closures.decide`, `patients.treatment_consents.decide`, `appointments.covers.assign`, `clinic.shifts.manage`, `clinic.clinical_settings.manage`, `clinic.head_delegations.manage`, `data_breaches.conclude`, `complaints.clinical.answer`, `data_requests.clinical.answer`, `guidelines.ask` |
| Quản trị | `clinic.settings.manage`, `accounts.view`, `accounts.update`, `accounts.roles.manage`, `roles.view`, `audit_logs.view`, `data_breaches.report`, `data_breaches.manage`, `complaints.manage`, `data_requests.manage` |
| Người duyệt thứ hai (khiếu nại về Trưởng khoa) | `complaints.head.answer`, và không có `complaints.clinical.answer` |
| Người quản lý thư viện | `guidelines.view`, `guidelines.import`, `guidelines.edit`, `guidelines.review`, `guidelines.publish`, `guidelines.archive` |

Trưởng khoa vẫn khám thì có thêm role bác sĩ. Quản trị không đọc hồ sơ bệnh án.

Permission chưa đủ để được chọn làm bác sĩ chính hay KTV: `PUT /api/accounts/{account}/clinic-role` (`accounts.roles.manage`) đặt số người bệnh tối đa, ngày bắt đầu hành nghề phục hồi chức năng và hạn chứng chỉ của bác sĩ, và kỹ năng của KTV. Không bỏ được vai trò khi người đó còn đang điều trị cho ai (`still_treating`).

Đăng ký hành nghề của bác sĩ và KTV (`staffing/practice_registration.go`, `accounts.roles.manage`):
- `GET /api/accounts/{account}/practice-registration` trả mọi phiên bản, mới nhất trước. `PUT` lưu số giấy phép, phạm vi, loại (`permanent` cơ hữu, `collaborator` cộng tác), ngày bắt đầu hành nghề, hạn giấy phép, nơi làm khác và giờ hành nghề mỗi tuần. Khác bản mới nhất ở bất cứ điểm nào thì thành phiên bản mới, chưa hoàn tất; giống hệt thì không ghi gì. Người không phải bác sĩ hay KTV thì từ chối (`not_a_clinician`).
- Giờ ở phòng khám không được trùng giờ nơi khác (`422`). Có nơi làm khác thì phải ghi cả giờ ở đó. Ca qua nửa đêm ghi thành hai khoảng.
- `PUT .../completion` ghi ngày hoàn tất cho phiên bản mới nhất; gửi phiên bản cũ thì trả `registration_changed`.
- Khi đã có đăng ký, ngày hành nghề và hạn giấy phép của bác sĩ lấy từ đó (ủy quyền ở mục 12 dùng hai ngày này); `clinic-role` không đổi được nữa.
- Chưa có phiên bản nào hoàn tất, hoặc giấy phép của bản hoàn tất mới nhất hết hạn vào ngày đó, thì không xếp được ca mới, không làm bác sĩ chính, KTV phụ trách hay bác sĩ khám thay (`not_registered`; `care.RequireRegistration`). Bản mới chờ hoàn tất không làm mất hiệu lực của bản hoàn tất trước đó. Ca và phân công đã có không bị động đến, và vẫn đặt lịch vào ca đã có được.
- Việc phải báo Sở Y tế (`practice_reports`): phiên bản đầu (`joined`) hoặc thay đổi (`changed`) trong 10 ngày; chỉ đổi giờ làm thì theo `hours_change_report_days`, chưa đặt số thì không có hạn và không nhắc; người đã có đăng ký mà bị khóa phần làm việc hoặc không còn là bác sĩ, KTV (`left`) trong 3 ngày làm việc. Hạn tính theo lịch luật định (9.5).
  - Các thay đổi chưa báo của một người gộp vào một việc, theo hạn sớm nhất. Ghi hoàn tất đăng ký thì việc đó khép lại. Người quay lại trước khi báo nghỉ thì việc báo nghỉ bị bỏ; đã báo rồi thì phải báo lại (`joined`).
  - `GET /api/practice-reports` trả các việc chưa báo, `PUT /api/practice-reports/{id}` ghi ngày đã báo. `practice_reports.remind` chạy mỗi giờ, nhắc người có `accounts.roles.manage` một lần trước hạn 2 ngày làm việc và một lần khi quá hạn.
- `GET /api/practice-registrations/export`: danh sách CSV mọi bác sĩ, KTV đang làm và phiên bản mới nhất của họ. Mỗi lần tải được ghi nhật ký.

### 9.10 Bài tập (`exercises`)
- 28 kỹ thuật của Quyết định 3553/QĐ-BYT có sẵn nhưng chưa dùng được. Người có `clinic.clinical_settings.manage` xem quy tắc rồi duyệt từng bài (`PUT /api/exercises/{id}/review`).
- Mỗi quy tắc có `version` trong code, tăng mỗi khi quy tắc đổi. Duyệt bài gửi `rules_version` đã đọc (khác bản đang chạy hoặc không gửi thì `409 wrong_state`; bỏ dùng thì không cần) và lưu vào `approved_rules_version`. Hai số khác nhau (`needs_new_review`) thì điều Bị khóa hoặc Chưa tới lúc theo quy tắc mới áp dụng ngay, còn lại là `missing_data` chờ duyệt: không thêm được vào nháp, bài đang tập không bị khóa mà lộ trình được đánh dấu cần xem lại.
- Nhóm của bài do bảng quy tắc cố định trong `exercises/catalogue.go` (28 kỹ thuật, theo bảng chống chỉ định của SRS) quyết định, không phải AI: `locked`, `not_yet`, `missing_data`, `caution`, `suitable`, lấy nhóm chặt nhất. Mỗi điều kiện trả lời Có, Không hoặc Chưa rõ: chưa rõ điều khóa hoặc chưa tới lúc thì là `missing_data`, chưa rõ điều thận trọng thì là `caution`. Kết quả nêu lý do của nhóm, kèm mục khám, vùng và giá trị gây ra.
- Bài không có quy tắc là `caution`, bác sĩ phải tự kiểm chống chỉ định và ghi vào ghi chú an toàn.
- Bài 42 bị khóa khi cả hai tay không chịu được lực (`arm_bears_weight`), hoặc câu cũ `arms_bear_weight` trả lời Không.
- Chống chỉ định của một vùng chỉ tính cho bài tập vùng đó. Bài 49, 50, 51, 53, 54, 202 xét riêng từng tay chân, bài 77 từng chân (`Regions` trong `care.ExerciseFit`); nhóm chung là nhóm chặt nhất. Gãy xương ghi theo vùng cũ: `arm`, `leg` tính cho cả hai bên, `trunk` hoặc không ghi vùng coi như có thể là cột sống, xương chậu.
- Không hỏi mà tính: 2 tuần đầu (ngày của lần khám, giờ Việt Nam), cấp cứu (lý do như ở 9.2, ghi đè giai đoạn không gỡ được), liệt mềm (giai đoạn lâm sàng đã xác nhận), liệt hai tay và cơ yếu (cơ lực). "Đang giai đoạn cấp" do bác sĩ trả lời.
- Ô bảng ghi "Tài liệu không ghi" được trả về trong `NotStated`; bài vẫn có thể `suitable`, nhưng không được gọi là an toàn.
- Cách đọc chặt hơn hoặc suy ra của nhóm, Trưởng khoa cần xem khi duyệt: thứ tự "phải có trước"; bài 45 "quá yếu" chỉ xét đứng và thăng bằng; bài 50 khóa cả khi chấn thương chưa bình phục vì không có mục khám riêng cho bong gân; bài 51 "chưa tự làm được động tác" là cơ lực dưới bậc 3; bài 53 thận trọng cả khi bệnh tim chưa ổn định hoặc chấn thương mới.

### 9.11 Tập luyện (`treatment/training.go`)
- KTV phụ trách hoặc tập thay ghi buổi tập một lần (`PUT /api/therapy-sessions/{id}/record`, `patients.therapy_sessions.record`), sau khi người bệnh đã đến. Bài không làm đủ phải có lý do.
- Buổi có tập phải ghi huyết áp và mạch, và phải nằm trong giới hạn của phòng khám (`training_*`). Chưa đặt giới hạn thì trả `setting_missing`; ngoài giới hạn là `vitals_out_of_range`. Buổi lượng giá chỉ cần ghi chú, và tự thành `recorded` khi điểm của chỉ định được lưu (9.4).
- Không ai được tập khi lộ trình tạm dừng, chưa có đồng ý điều trị hoặc đang có cảnh báo mở. Lộ trình cần xét lại chỉ nhắc bác sĩ chính, họ quyết định có tạm dừng không; bài bị khóa sau khi khám thì không tập được.
- Nghỉ tập quá `reassess_after_absent_days` thì phải khám lại trước khi tập tiếp ở phòng khám (`absent_too_long`).
- Buổi tập không tập được bài nào là `not_done` và không tính vào số buổi được chỉ định.
- Người bệnh, hoặc người quyết định thay, xem bài tập hôm nay ở `GET /api/me/exercises` và ghi kết quả từng lần.

### 9.12 Thấy không ổn (`treatment/alerts.go`)
- Người bệnh, người quyết định thay, bác sĩ chính hoặc KTV báo triệu chứng (`POST /api/episodes/{id}/alerts`). Mọi bài tập dừng ngay, trừ mức Chỉ ghi nhận; báo thêm thì cộng vào cảnh báo đang mở và chỉ có thể nâng mức.
- Bảng dấu hiệu 3 mức. Cố định trong mã ở mức `urgent`, không có thiết lập nên không ai hạ được: E1 gồm méo miệng, yếu tê, nói khó; E2 đến E6 gồm đau ngực hoặc khó thở, ngất hoặc co giật, sặc rồi khó thở, ngã nghi gãy xương, lú lẫn đột ngột. Giao diện hiện số cấp cứu 113 khi khẩn cấp. Té ngã, đau tăng, chóng mặt, mệt mỏi và triệu chứng khác theo thiết lập `sign_level_*` do người có `clinic.clinical_settings.manage` chọn, mặc định `attention`. "Triệu chứng khác" không chọn được `note`.
- Mức `note` chỉ lưu: cảnh báo được lưu ở trạng thái đã đóng, không báo ai, không dừng bài tập. Người điều trị xem ở `GET /api/episodes/{id}/alerts` (20 lần báo mới nhất).
- Chỉ bác sĩ chính đóng cảnh báo và cho tập lại, kèm kết quả. Cảnh báo khẩn cấp phải khám lại trước (`not_examined`), trừ khi là báo nhầm.
- Cảnh báo quá `alert_urgent_result_minutes` hoặc `alert_caution_accept_minutes` mà chưa đóng thì báo một lần cho người có `patients.roadmaps.view_all`.
- Cảnh báo ghi nguồn (`source`: `app`, `chatbot`) của lần báo mới nhất.
- Phần AI nhận ra dấu hiệu cấp cứu thì gọi `POST /api/chat/emergency-signs` (`treatment/chat_alerts.go`, BR-67-05, 67-17) với mã triệu chứng khẩn cấp; câu trả lời luôn có `call_113`, và giao diện phải hiện 113 trước khi gọi. Nhân viên hỏi trong lúc làm việc: không tạo gì. Người bệnh, người quyết định thay, người nhà đang liên kết (không cần nhóm hay đồng ý nào): tạo cảnh báo `urgent` cho đợt đang điều trị; liên kết nhiều người bệnh thì chọn trước, chọn người không liên kết thì `403` và ghi nhật ký; không có đợt thì `no_episode`. Cùng `client_key` thì không báo thêm. Nhật ký lỗi không chặn cảnh báo (QC-25). Giao diện chat hiện khung này khi câu trả lời có phần `data-emergencySign` (`{symptoms}`); bộ nhận dấu hiệu chưa có nên máy chủ chưa gửi phần đó.
- Cảnh báo từ chatbot còn báo cho những người nhà khác đang liên kết "Có báo cấp cứu", không có triệu chứng, tên hay thông tin lâm sàng (BR-70-10). Cảnh báo từ nút "Thấy không ổn" chưa báo người nhà.

### 9.13 File làm bằng chứng (`uploads`)
`POST /api/treatment-consent-files` nhận thẳng file (PDF, JPEG, PNG, tối đa 10 MB; loại đọc từ nội dung), lưu trong bucket riêng tư. Chỉ người tải lên dùng được file cho một lần đồng ý. Người xem được lộ trình tải lại qua `GET /api/treatment-consents/{id}/file`.

Ảnh giấy ra viện dùng cùng cách: `POST /api/discharge-paper-files` (`patients.visits.manage`), rồi gắn vào lần khám bằng `outpatient_fitness.discharge_paper_file_id`. Các lần khám sau của cùng người bệnh dùng lại được; file của người khác thì không. `GET /api/examinations/{id}/discharge-paper` chỉ dành cho bác sĩ chính, bác sĩ khám thay và người có `patients.roadmaps.view_all`; KTV không mở được.

Nguyện vọng điều trị người bệnh đã ghi trước: `POST /api/advance-wish-files` (`patients.treatment_consents.decide`), gắn vào quyết định của phòng khám và xem lại như file đồng ý điều trị.

Giấy của người đại diện: `POST /api/representative-paper-files` và `/api/identity-paper-files`, xem lại ở `GET /api/representatives/{id}/paper` và `/identity`. Chỉ người có `patients.update`; mỗi lần xem đều ghi nhật ký.

### 9.14 Dữ liệu bỏ định danh cho phần AI (`treatment/chat_context.go`)
- Phần AI gọi `treatment.Feature.ChatContext`; `GET /api/patients/{id}/chat-context?as=` trả đúng dữ liệu đó. Server tự đọc, không nhận dữ liệu người bệnh từ trình duyệt.
- Người bệnh và người quyết định thay nhận cả bốn nhóm; người nhà chỉ nhận nhóm đang được mở, nhóm khác là `null`. Điều kiện như khi hỏi về người bệnh (mục 5), xét lại ở mỗi lần gọi. Người khác, kể cả nhân viên: `403` và ghi `access.denied`.
- Ghi nhật ký `chat.context_read` kèm tên nhóm trước khi đọc; không ghi được thì không trả gì (BR-70-11).
- Lịch (G1): giờ và loại của các buổi sắp tới. Lộ trình (G2): chỉ bản đã duyệt, gồm tên kỹ thuật, vùng, số ngày tập tại nhà mỗi tuần, số lần mỗi ngày, đang khóa hay tạm dừng. Tiến triển (G3): Barthel, FIM, cách đây mấy ngày, số lần đã tập trong 14 ngày. Hồ sơ (G4): giai đoạn lâm sàng đã xác nhận, giai đoạn thời gian, thể đột quỵ, bên liệt, mã mục khám và câu trả lời theo mã.
- Không nhóm nào có tên, ngày sinh, tuổi, giới, địa chỉ, điện thoại, giấy tờ, mã người bệnh, ảnh, video, chẩn đoán dạng chữ, ngày khởi phát, bệnh nền, thuốc, liều, dấu hiệu dừng hay bất kỳ ghi chú nào. Kiểu trả về chỉ khai báo các trường được phép.

### 9.15 Tài liệu nguồn đổi (`treatment/source_changes.go`)
- Nguồn còn hiệu lực là đoạn của bản sửa đổi đang ban hành, thuộc văn bản đã có hiệu lực và chưa bị văn bản đã có hiệu lực thay thế.
- `UpdateSources` xét trích dẫn của mọi bản nháp và lộ trình đã duyệt thuộc đợt đang điều trị (BR-64-04, 69-01, 69-02, 69-06). Trích dẫn vừa mất hiệu lực được đánh dấu `inactive_since`; có hiệu lực lại thì xóa dấu. Bản nháp thành `outdated` và bác sĩ chính được báo; lộ trình đã duyệt thành "Cần xem lại", người bệnh vẫn tập. Nhờ dấu này mỗi trích dẫn chỉ được báo một lần, kể cả sau khi bác sĩ đã xem lại.
- `guidelines` gọi `OnChange` sau khi transaction lưu trữ hoặc ban hành đã xong; `api` nối nó với `UpdateSources`, nên `guidelines` không import `treatment`. Lỗi chỉ được ghi log, việc ban hành vẫn thành công. Việc nền `roadmaps.check_sources` chạy mỗi 5 phút để bắt văn bản bị thay theo ngày và lần cập nhật bị lỗi.
- `is_in_force` của mỗi trích dẫn cho biết mục nào đang mất nguồn.
- Chưa so sánh nội dung giữa hai bản sửa đổi (BR-69-05): mỗi lần ban hành, kể cả chỉ sửa lỗi chữ, mọi đoạn cũ đều mất hiệu lực, nên mọi bản nháp trích văn bản đó phải làm lại và mọi lộ trình trích nó phải được xem lại. Chưa nhắc lại sau 2 ngày làm việc.

## 10. Thông báo (`notifications`)
- `GET /api/me/notifications`, `PUT /api/me/notifications/{id}/read`: thông báo trong ứng dụng của chính tài khoản.
- Mỗi thông báo cũng được gửi qua email, không gửi SMS (`notifications/emails.go`, việc nền `notifications.email` mỗi phút): chỉ khi chưa đọc, tạo trong 24 giờ qua và tài khoản đã xác minh email. Email chỉ có tiêu đề và lời mời mở ứng dụng, không có nội dung thông báo. Gửi lỗi thì phút sau thử lại, không ảnh hưởng thao tác đã tạo thông báo; `Idempotency-Key` của Resend tránh gửi trùng. Resend từ chối hẳn (`422`) thì bỏ qua email đó.

## 11. Sự cố lộ dữ liệu (`databreaches`)
- `POST /api/data-breaches` (`data_breaches.report`), `GET`, `PATCH /api/data-breaches/{id}` (`data_breaches.manage` hoặc `data_breaches.conclude`). Chỉ `data_breaches.conclude` được kết luận mức độ.
- Hạn tính theo giờ liên tục, không trừ ngày nghỉ: 24 giờ để báo một vụ tấn công, 72 giờ để báo cơ quan chuyên trách và người bệnh. Server nhắc người có quyền khi đã qua nửa thời hạn và khi hết hạn.

## 12. Ủy quyền khi trưởng khoa vắng (`delegations`)
- `GET/POST /api/head-delegations`, `DELETE /api/head-delegations/{id}` (`clinic.head_delegations.manage`): cho một bác sĩ khác mượn một vai trò mà trưởng khoa đang giữ trực tiếp, từ ngày đến hết ngày. Người tạo hoặc thu hồi phải tự có mọi quyền của vai trò đó (3.4); quyền đang mượn không tính, nên người thay không tự gia hạn được. Quản trị không có quyền chuyên môn thì không ủy quyền thay được, trừ `SUPER_ADMINS`.
- `GET /api/head-delegations/options`: những vai trò tài khoản này được cho mượn (và người đang giữ), cùng các bác sĩ có thể thay. Trưởng khoa không cần quyền xem mọi tài khoản và vai trò.
- Người thay phải là bác sĩ đang hoạt động, hành nghề phục hồi chức năng từ 36 tháng, chứng chỉ còn hạn đến hết ngày cuối.
- Bắt buộc có file văn bản (`POST /api/head-delegation-files`, đọc lại ở `GET /api/head-delegations/{id}/document` và `/approval`). Mỗi vai trò của một người chỉ có một người thay mỗi lúc (`delegation_overlaps`).
- Vắng từ 90 ngày phải có văn bản chấp thuận (`approval_document_missing`). Các ủy quyền nối tiếp nhau tính là một lần vắng.
- Quyền được tính lại ở mỗi request nên tự có hiệu lực, tự hết hạn và mất ngay khi thu hồi hoặc khi trưởng khoa không còn giữ vai trò. Vai trò mượn chỉ thêm quyền. Trưởng khoa vẫn giữ quyền của mình trong lúc vắng.
- Nhật ký ghi `acting_for` khi request dùng quyền chỉ có nhờ ủy quyền. Ủy quyền hết hạn cũng được ghi.
- Nhắc trưởng khoa, người thay và người có `clinic.head_delegations.manage` khi vắng đủ 15, 90 và 180 ngày.

## 13. Khiếu nại (`complaints`)
- Ba kênh: ứng dụng (`POST /api/me/complaints`, mọi tài khoản), tại quầy và điện thoại (`POST /api/complaints`, `complaints.receive`). Mỗi đơn là chuyên môn (`clinical`) hoặc hành chính (`administrative`), kèm cờ có liên quan tới Trưởng khoa (`is_about_head`). Không giới hạn số đơn mỗi người.
- Hai hạn đếm từ ngày nhận theo ngày làm việc luật định (9.5): báo đã nhận trong 3 ngày, trả lời trong `complaint_answer_working_days`. Đơn gửi từ ứng dụng được ghi là đã báo ngay.
- Người trả lời: đơn chuyên môn là người có `complaints.clinical.answer`; đơn hành chính là `complaints.manage`; đơn về Trưởng khoa là người duyệt thứ hai (9.9). Người gửi và người bệnh trong đơn không trả lời đơn đó.
- Ai thấy gì (`complaints/visibility.go`, xét từ trên xuống):

| Người xem | Thấy |
|---|---|
| Người gửi | Toàn bộ; lý do chuyển loại ghi trước 30/12/2026 thì không (khi đó chỉ viết cho nhân viên) |
| Người bệnh trong đơn | Không |
| `SUPER_ADMINS` | Toàn bộ, mỗi lần mở được ghi |
| Trưởng khoa, đơn về Trưởng khoa | Không |
| Người trả lời | Toàn bộ |
| `complaints.receive` hoặc `complaints.manage`, đơn hành chính không về Trưởng khoa | Toàn bộ |
| `complaints.receive` hoặc `complaints.manage`, đơn khác | Kênh, loại, hạn, trạng thái |
| Còn lại | Không |

- `GET /api/complaints?status&is_overdue`, `GET /api/complaints/{id}`, `GET /api/me/complaints`. Danh sách cho biết lịch nghỉ đang dùng (`calendar`), để màn hình ghi rõ hạn chưa trừ ngày nghỉ, và số ngày làm việc trả lời đang cấu hình (`answer_working_days`), để báo trước cho người sắp gửi.
- Người đọc được đơn thấy ai trả lời theo vai trò (`answering_role`: Trưởng khoa, Quản trị, người duyệt thứ hai, hoặc không ai trong ứng dụng), ai đã báo nhận, chuyển và trả lời, và lúc gửi, chuyển, hẹn lại, trả lời. Mỗi đơn chỉ giữ lần chuyển và lần hẹn lại gần nhất; lần hẹn lại trước 30/12/2026 không có giờ.
- Màn hình của người gửi ghi riêng hai ý là người nhận khiếu nại và người trả lời, không liệt kê ai đọc được nội dung (bảng trên vẫn là quy tắc quyền đọc), và không nói rằng chỉ người nhận đọc được. Ngoài ra ghi đang khiếu nại vẫn khám và tập như thường, và vẫn có quyền khiếu nại, khởi kiện ở nơi khác (QC-45). Với khiếu nại về Trưởng khoa, màn hình chi tiết chỉ ghi người trả lời và form gửi không ghi hai ý này.
- Người gửi chọn cách nhận câu trả lời (`wanted_via`, `wanted_contact`): qua ứng dụng, gọi điện thoại hoặc bằng văn bản. Đây là quyết định của người dùng, SRS không quy định. Lễ tân ghi thay người gửi thì không có lựa chọn qua ứng dụng. Trả lời theo cách khác thì phải ghi lý do (`other_via_reason`) cho người gửi đọc; thư trả lời khiếu nại về Trưởng khoa khi không ai được trả lời thì không cần. Số điện thoại và địa chỉ chỉ nằm trong `details`, không vào nhật ký hay thông báo.\n- Người không phải người gửi mở một đơn và thấy toàn bộ thì nhận thêm `handling`: người trả lời được lúc này theo đúng quy tắc người trả lời (tài khoản `SUPER_ADMINS` được đánh dấu riêng), bác sĩ chính (chỉ đơn chuyên môn), người ghi đơn tại quầy hoặc điện thoại, và `can_open_record` theo đúng quyền của `GET /api/patients/{id}`. Đơn không gắn người bệnh thì lấy hồ sơ của chính tài khoản người gửi, nếu có; không có thì không đoán. Đơn không ghi số điện thoại người gửi thì lấy số ở hồ sơ người bệnh hoặc hồ sơ người đại diện của họ.
- Màn hình nêu tên ai thì kèm chức danh. Nơi nhiều vai trò cùng làm được (nhận, chuyển, trả lời khiếu nại và yêu cầu dữ liệu; chấm điểm Barthel, FIM), API gửi kèm `*_title` lấy theo quyền mà tài khoản được cấp cho chính thao tác đó (`head`, `second_approver`, `doctor`, `therapist`, `reception`, `admin`). Quyền có chỉ vì là tài khoản `SUPER_ADMINS` thì không có chức danh. Chức danh được tính lúc đọc, theo vai trò hiện có.
- `PUT /api/complaints/{id}/acknowledgement` (người thấy toàn bộ, trừ người gửi), `routing`, `extension`, `answer` (người trả lời). Chuyển loại cần lý do, người gửi đọc được lý do đó, và hạn giữ nguyên. Gia hạn phải sau hạn hiện tại, có lý do, báo người gửi và giữ lại hạn đầu. Đơn đã trả lời thì `409 already_answered`; người có `complaints.head.answer` mà không đủ điều kiện nhận `409 needs_second_approver`.
- Không ai đủ điều kiện trả lời đơn về Trưởng khoa (`needs_paper_answer`): `complaints.manage` ghi đã báo và ghi đã gửi thư, không nhập nội dung; `SUPER_ADMINS` mở đơn để soạn thư.
- Nhắc (`complaints.remind`, mỗi giờ): mỗi hạn tối đa hai lần, một lần vào ngày hạn và một lần khi đã qua. Thông báo không chứa nội dung đơn.

## 14. Yêu cầu về dữ liệu (`datarequests`)
- Sáu loại (`kind`): xem, sửa, cung cấp, hạn chế, phản đối, xóa. Dữ liệu của người bệnh (`subject=patient`) hoặc của tài khoản (`subject=account`), phần hành chính, chuyên môn, tài khoản hoặc tệp (`about`).
- Hai hạn tính từ ngày nhận theo lịch nghỉ luật định (9.5): phản hồi trong 2 ngày làm việc; làm xong trong 10 ngày (xem, sửa, cung cấp), 15 ngày (hạn chế, phản đối) hoặc 20 ngày (xóa). Ngày đã báo được lưu cùng yêu cầu, đổi lịch sau này không dời hạn.
- Người xử lý mặc định: hành chính là lễ tân (`data_requests.receive`), tài khoản và tệp là `data_requests.manage`, chuyên môn là bác sĩ chính (`patients.roadmaps.approve`); không có bác sĩ chính thì người có `data_requests.clinical.answer`. Người yêu cầu và người bệnh trong yêu cầu không xử lý yêu cầu đó.
- Ai được yêu cầu về dữ liệu người bệnh (`datarequests/requester.go`); ai cũng được yêu cầu về tài khoản của mình:

| Người gửi | Được |
|---|---|
| Người bệnh đang tự quyết, hoặc người lớn còn chờ đánh giá (gửi yêu cầu không phải là đồng ý, QC-46) | Có |
| Người bệnh dưới 18, đã được đánh giá không tự quyết được, hoặc có người đại diện theo quyết định của tòa hay quyết định giám hộ | Không |
| Người đại diện được quyết về dữ liệu (giấy khai sinh của trẻ, quyết định giám hộ, quyết định của tòa) | Có |
| Người ký tạm, người đại diện do người bệnh hoặc gia đình chọn, theo ủy quyền, của tổ chức, người nhà được chia sẻ (BR-60-31, BR-70-13) | Không |

- `GET /api/me/data-requests/options` cho biết được yêu cầu về người bệnh nào, và số ngày của từng loại (`acknowledge_working_days`, `allowances`) để báo trước khi gửi, và tên bác sĩ chính của từng người bệnh (`main_doctor`); `POST`, `GET /api/me/data-requests`: server tự xác định người gửi từ tài khoản, không cần đồng ý dùng ứng dụng. Sai người thì `409 not_entitled` và được ghi nhật ký. Người bệnh không tồn tại cũng trả lời như vậy, để không dò được ai là người bệnh.
- Tại quầy, `POST /api/data-requests` (`data_requests.receive`): lễ tân chọn người bệnh hoặc người đại diện đang hiệu lực và phải xác nhận đã kiểm giấy tờ (không lưu số giấy tờ). Yêu cầu về tài khoản chỉ ghi thay khi tài khoản đã bị khóa (`account_email`). Không ai tự ghi yêu cầu của mình.
- Ai thấy gì (`datarequests/visibility.go`, xét từ trên xuống):

| Người xem | Thấy |
|---|---|
| Người gửi là người đại diện đã hết vai trò | Kênh, loại, hạn, trạng thái, người xử lý |
| Người gửi | Toàn bộ; lý do chuyển người xử lý ghi trước 30/12/2026 thì không (khi đó chỉ viết cho nhân viên) |
| Người bệnh trong yêu cầu mà không phải người gửi | Không |
| `SUPER_ADMINS` | Toàn bộ, mỗi lần mở được ghi |
| `data_requests.receive`, `data_requests.manage` | Phần không phải chuyên môn: toàn bộ. Phần chuyên môn: kênh, loại, hạn, trạng thái, người xử lý |
| Bác sĩ chính của người bệnh, `data_requests.clinical.answer` (Trưởng khoa được đọc mọi bệnh án) | Phần chuyên môn: toàn bộ |
| Còn lại | Không |

- `GET /api/data-requests?status&is_overdue`, `GET /api/data-requests/{id}`: cần một trong ba permission trên hoặc `patients.roadmaps.approve`. Nhật ký về yêu cầu không ghi nội dung yêu cầu.
- Người đọc được yêu cầu thấy vai trò đang xử lý (`handler_role`; `head` khi không có bác sĩ chính), tên bác sĩ chính hiện tại khi đến lượt bác sĩ xử lý (`main_doctor`), ai đã báo cách xử lý, chuyển và trả lời, và lúc gửi, chuyển, gia hạn, trả lời. Mỗi yêu cầu chỉ giữ lần chuyển gần nhất; gia hạn trước 30/12/2026 không có giờ.
- Màn hình của người gửi ghi riêng hai ý là người nhận yêu cầu và người trả lời, không liệt kê ai đọc được nội dung (bảng trên vẫn là quy tắc quyền đọc). Ngoài ra ghi quyền khiếu nại tới phòng khám, cơ quan khác hoặc khởi kiện, và bản sao bệnh án gốc phải xin bằng văn bản (BR-70-14).
- Người làm một bước gửi lại đúng bước đó thì không đổi gì, kể cả khi yêu cầu đã chuyển sang người khác.
- `PUT /api/data-requests/{id}/acknowledgement` (người xử lý hoặc `data_requests.manage`): ghi cách phòng khám sẽ làm (`plan`), người xử lý và cách báo người yêu cầu; gọi lại khi đang xử lý thì đổi cách làm. Chỉ chọn báo qua ứng dụng khi người yêu cầu còn đăng nhập được, ở mọi bước. Người không đọc được yêu cầu chuyên môn chỉ gửi được câu mẫu, không ghi đè lời của bác sĩ. `needs_outside_party` tính lại hạn từ ngày nhận (15, 20, 30 ngày), không tính là gia hạn, chỉ làm được trước khi quá hạn (`409 overdue`) và chưa gia hạn, và không bỏ được.
- `PUT /api/data-requests/{id}/handler` (người xử lý, hoặc `data_requests.manage` với yêu cầu họ đọc được): đổi phần dữ liệu (`about`) và người xử lý, bắt buộc có lý do, người gửi đọc được. Đổi người xử lý ở bước báo cách xử lý không hỏi lý do, nên lý do của lần chuyển trước bị xóa. Phần chuyên môn chỉ do `main_doctor` xử lý, phần khác do `reception` hoặc `admin`. Lễ tân và Quản trị không chuyển được yêu cầu chuyên môn về phần khác.
- `PUT /api/data-requests/{id}/extension` (người xử lý): gia hạn một lần, khi chưa quá hạn, có lý do; hạn mới sau hạn cũ và không quá 10 ngày (xem, sửa, cung cấp), 15 ngày (hạn chế, phản đối) hoặc 20 ngày (xóa). Hạn cũ vẫn được giữ; người yêu cầu được báo. `409 already_extended`, `409 overdue`.
- `PUT /api/data-requests/{id}/answer` (người xử lý): kết quả (`done`, `partly_done`, `refused`), câu trả lời và cách báo; trả lời rồi thì không đổi (`409 already_answered`). Trả lời khi chưa phản hồi thì tính luôn là đã phản hồi. Hạn chế và phản đối chỉ được ghi và làm thủ công.
- Yêu cầu xóa: server liệt kê phần phải giữ (`kept`), lý do và căn cứ (CS-09), để không ai bỏ sót; không trả lời được là `done`. Chưa có hồ sơ nào đủ cũ để hủy. Yêu cầu đã trả lời giữ nguyên danh sách đã báo. Người bệnh: bệnh án, bằng chứng đồng ý, nhật ký xem. Tài khoản: nhật ký đăng nhập, và bằng chứng đồng ý nếu tài khoản là của người bệnh hoặc người đại diện.
- Xóa được gì lúc này: chỉ ảnh đại diện (`erase=["avatar"]`, người xử lý có thêm `data_requests.manage`). Tệp bị xóa sau khi giao dịch xong; xóa tệp lỗi thì chỉ cảnh báo. Không chức năng nào ở đây xóa bệnh án, đồng ý, tệp tải lên hay nhật ký. Chức năng video hoặc chat sau này phải thêm phần xóa của mình ở đây.
- Nhắc hạn (`data_requests.remind`, mỗi giờ): phản hồi vào ngày hạn và khi quá hạn, chỉ khi chưa phản hồi; làm xong khi còn 2 ngày làm việc và khi quá hạn. Người nhận là người xử lý và `data_requests.manage`; mỗi mốc một lần, hai hạn đến cùng lúc chỉ gửi một thông báo, thông báo không chứa nội dung yêu cầu.

## 15. Phiếu sự cố chuyên môn (`incidents`)
- Theo SRS BR-104-14. Phiếu tách khỏi hồ sơ người bệnh: không liên kết tới bản ghi người bệnh, người bị ảnh hưởng ghi bằng chữ.
- `POST /api/incidents` (`incidents.report` hoặc `incidents.handle`): nơi, lúc xảy ra, mô tả, đánh giá ban đầu (nhẹ, trung bình, nặng), mức NC0 đến NC3, tình trạng, xử lý ban đầu, đã báo người bệnh và người nhà chưa, người chứng kiến. Người lập là người báo cáo.
- Mức NC2, NC3 hoặc đánh giá ban đầu là nặng: báo ngay người có `incidents.handle`. Thông báo không kèm nội dung phiếu.
- Chỉ người lập và người có `incidents.handle` (Trưởng khoa; `SUPER_ADMINS` cũng có mọi quyền) xem được. Người khác mở phiếu nhận `403` và bị ghi nhật ký.
- `PATCH /api/incidents/{id}` (`incidents.handle`): xếp lại mức, nhóm sự cố, nhóm nguyên nhân, cách phòng ngừa. Nội dung người báo cáo ghi giữ nguyên.
- Hạn ghi cách phòng ngừa là 60 ngày từ ngày lập; nhắc khi hết nửa hạn và khi đến hạn, cho đến khi có nội dung.
- Báo Sở Y tế làm ngoài hệ thống.

## 16. Người nhà (`caregivers`)
- Người kiểm soát là người bệnh tự quyết được, hoặc người đại diện theo pháp luật (`may_consent_to_data`). Người đại diện do gia đình chọn không mở được chia sẻ.
- Tạo mã mời (`POST /api/me/caregiver-invitations`, dùng một lần, 48 giờ, chỉ lưu mã băm) → người nhà nhập mã (`.../redeem`) → người kiểm soát duyệt và chọn nhóm (`PUT /api/me/caregivers/{id}`). Người kiểm soát từ chối, gỡ; người nhà tự gỡ (`DELETE`).
- Nhóm: `schedule` (luôn có), `roadmap` (xem và đánh dấu bài tại nhà), `progress`, `record`, `ask_ai`. Quyền xét ở mỗi lần gọi; cần người bệnh đồng ý mục đích `sharing`. Thu hẹp quyền không cần đồng ý này.
- Người bệnh xem hồ sơ (`GET /api/patients/{id}/record`) và ai đã dùng dữ liệu (`GET /api/me/access-log`). Lần xem của người nhà được ghi nhật ký trước khi trả dữ liệu.
- Người nhà có `roadmap` đánh dấu và gửi video thay người bệnh.
- Chưa làm: xác nhận bằng OTP hoặc chữ ký, lễ tân hỗ trợ tại quầy, liên kết chờ duyệt tự hết hạn, `ask_ai` tự bật sẵn. Bản thật chưa ghi được mục đích `sharing` (BE-12) nên chưa chia sẻ được.

## 17. Tập tại nhà
- Chỉ trả bài khi đã đồng ý điều trị và có địa chỉ nơi tập (`PUT /api/patients/{id}/training-address`).
- Đánh dấu lưu người nhập, `done_at` (giờ tập) và giờ nhận; nhận muộn tối đa 7 ngày. Bài đã dừng mà đánh dấu trước đó gửi muộn vẫn được lưu và báo bác sĩ chính.
- Video (`PUT /api/exercise-results/{id}/video`): cần đồng ý mục đích `video`, MP4 hoặc MOV, tối đa 2 phút và 100 MB, mỗi lần tập một video. Người bệnh, người đại diện, người nhà có `roadmap`, bác sĩ chính và KTV phụ trách xem (`GET /api/exercise-videos/{id}`); mỗi lần xem ghi nhật ký trước khi trả.
- Bỏ 3 ngày phải tập liên tiếp: báo KTV. Dưới 50% trong 7 ngày: báo bác sĩ chính. Không báo người nhà.
- `GET /api/me/home` trả `no_roadmap`, `active`, `paused` hoặc `closed`, kèm số 113.
- Chưa làm: ô cam kết khi đánh dấu (BR-78-04), KTV nhận xét video, tập tại nhà sau khi đóng đợt, màn hình tải video. Cảnh báo bỏ tập tính cả những ngày lộ trình từng tạm dừng. Bản thật chưa ghi được mục đích `video` (BE-12).

## 18. Nằm viện và người bệnh đã mất
- Nhãn nằm viện hủy lịch, khóa bài, không đếm vắng, không nhắc; chỉ lần khám đủ điều kiện của bác sĩ chính gỡ được. Quá 30 ngày thì nhắc bác sĩ chính một lần để quyết định.
- `PUT /api/patients/{id}/death-report` (bác sĩ chính hoặc lễ tân): dừng tin nhắn cho phía người bệnh, hủy lịch, báo bác sĩ chính.
- Bác sĩ chính đóng đợt lý do `deceased`: khóa tài khoản, xóa phiên đăng nhập, kết thúc liên kết người nhà.
- Báo nhầm (`DELETE` cùng đường dẫn, bác sĩ chính): gỡ tin, mở lại tài khoản. Lịch đã hủy phải đặt lại; đợt đã đóng thì mở đợt mới.

## 19. Vắng buổi và mất liên lạc
- Vắng đủ số buổi liền: báo bác sĩ chính và giao lễ tân gọi. Trước khi chờ đóng cần đủ số cuộc gọi, khác ngày và khác khung 2 giờ.
- Bác sĩ chính chọn: liên lạc thêm (hạn mới), báo Trưởng khoa (`/api/episodes/{id}/absence-reviews`), hoặc đóng lý do `lost_contact` (chờ 21 ngày, có thông báo).
- Người chưa tự quyết được, bị gắn cờ năng lực, hoặc đã được bác sĩ báo Trưởng khoa: Trưởng khoa đồng ý trước (`PUT /api/absence-reviews/{id}/head-decision`) mới chờ đóng.
- Hệ thống không tự đóng. Người bệnh quay lại thì rút yêu cầu, đợt vẫn mở; vắng quá `reassess_after_absent_days` thì phải khám lại trước khi tập.

## 20. Đóng đợt và đợt tiếp theo
- Lý do `completed` bắt buộc trả lời đủ 6 mục của danh mục kiểm; mục thiếu phải ghi lý do.
- `follow_up_on` đặt tái khám (không cho `lost_contact`, `deceased`, `out_of_scope`); lễ tân được giao gọi xếp lịch.
- `GET /api/episodes/{id}/closure/form` xuất phiếu; chưa ký cam kết thì ghi "chưa ký".
- Đợt mở trong `continuation_days` sau khi đóng vì mất liên lạc hoặc xin dừng ghi `continues_episode_id`.
- Video bài tập của đợt đã đóng được xóa mỗi giờ. Hệ thống chưa lưu lịch sử hỏi đáp AI nên chưa có gì để xóa.
- Chưa làm: ký cam kết bằng OTP, chuyển sang tập tại nhà sau khi đóng.

## 21. Cho nhân sự nghỉ
- Người quản lý tài khoản ghi ngày nghỉ, xem việc chưa chuyển (đợt đang phụ trách, lịch khám, buổi tập, đề nghị, cảnh báo) ở `GET /api/accounts/{account}/open-work`. Danh sách chỉ có mã, không có tên người bệnh.
- Tạm dừng dịch vụ (`PUT .../leave/suspension`): không đặt thêm lịch, không nhận thêm người bệnh. Giấy phép bác sĩ hết hạn cũng vậy, tự động.
- Hoàn tất (`PUT .../leave/completion`) chỉ khi không còn việc: gỡ vai trò và kỹ năng KTV, `max_patients` về 0, hủy ca chưa tới. Hồ sơ, nhật ký và phần Cá nhân giữ nguyên.
- Chưa làm: nhắc báo Sở Y tế trong 3 ngày làm việc.

## 22. Mất kết nối và nhập bù
- Người có `outages.manage` ghi giờ bắt đầu (`POST /api/outages`), giờ hết (`PUT .../end`) và đóng (`PUT .../closure`). Chỉ đóng được khi số tờ giấy bằng số mục đã nhập.
- Mỗi mục nhập bù (`POST .../entries`) giữ giờ xảy ra và giờ nhập, nhãn "nhập bù". Quyền xét theo giờ xảy ra: người phụ trách lúc đó; điểm danh, lịch hẹn, cuộc gọi cần `appointments.manage`.
- Hồ sơ đã có bản mới hơn: giữ cả hai, bác sĩ chính chọn (`PUT /api/backfill-entries/{id}/choice`). Giấy ghi khóa bài thì khóa.
- Buổi tập trong lúc sự cố chưa đóng không tự thành vắng. Ngày máy chủ ngừng được cộng vào hạn đóng đợt đang chờ và không tính là bỏ tập.
- Việc tự chạy bị lỡ: các job đều chạy lại an toàn nên tự bù ở lần chạy kế tiếp.
- Chưa làm: nhập bù ghi thành văn bản kèm mã bản ghi, chưa tự tạo lần khám hay kết quả buổi tập; hủy buổi vì sự cố phòng khám.

## 23. Gói dự phòng và kiểm sau khôi phục
- `POST /api/downtime-packs` tạo tệp của người gọi cho một ngày (hôm nay đến 7 ngày tới): trang HTML mã hóa AES-GCM, mở bằng mật khẩu trong trình duyệt không cần mạng. Máy chủ không lưu tệp và mật khẩu.
- `reception` (`appointments.manage`): giờ hẹn, tên, số điện thoại, bác sĩ, KTV; không có thông tin y khoa.
- `clinical`: chỉ người bệnh mình phụ trách hoặc tập, khám thay trong ngày đó.
- Ghi ai tạo, tạo cho ai; giờ mở được ghi bù ở `POST .../openings`. 6 giờ và 17 giờ nhắc tải gói.
- `GET /api/restore-check` (`outages.manage`): bài đang khóa, lộ trình tạm dừng, đồng ý đã rút.
- Chưa làm: sao lưu cơ sở dữ liệu mỗi giờ là việc của hạ tầng (Dokploy), không nằm trong mã; kiểm video và lịch sử hỏi đáp đã xóa.
