# Đặc tả Backend PreludeHealth (Go — Permission-Based Auth)

Tài liệu này là đặc tả chuẩn cho `backend/` sau khi chuyển hoàn toàn sang **Permission-Based Auth System (RBAC + PBAC động)** trên nền tảng Go (Huma v2 + `net/http` + Ent + Goose + Grafana AI SDK).

## 1. Kiến trúc tổng thể (Agent-First Vertical Slice)

- **HTTP & OpenAPI 3.1**: Huma v2 (`humago` trên Go stdlib `net/http.ServeMux`). TypeScript client SDK được sinh trực tiếp từ `go run ./cmd/openapi`.
- **ORM & Migration**: Ent (`ent/schema/`) + SQL migrations có phiên bản (`ent/migrate/migrations/`), sinh từ schema bằng `go run ./cmd/migration <tên>` và chạy bằng Goose nhúng trong binary (`server -migrate`).
- **Cấu trúc mã nguồn**: Vertical Slice Architecture (`internal/platform/` tối giản + `internal/features/<slice>/` colocate endpoint, logic, DTO và test).
- **AI**: Gọi Claude qua Messages API của Anthropic trên Vercel AI Gateway: Grafana AI SDK cho chat (tương thích `@ai-sdk/react`), Anthropic SDK cho đọc PDF theo lô. Anthropic không có embedding nên vector gọi `/v1/embeddings` của gateway bằng `net/http`.

## 2. Hệ thống xác thực (Authentication)

### 2.1 Tài khoản & Mật khẩu
- Bảng: `accounts`, `refresh_tokens`, `verification_codes`.
- Đăng nhập bằng `email` + `password` (chỉ dùng email, không dùng số điện thoại).
- Mật khẩu băm bằng **Argon2id** (PHC format, salt ngẫu nhiên 16 byte mỗi tài khoản). Không giữ fallback legacy bcrypt.
- Sai mật khẩu **5 lần liên tiếp**: khóa đăng nhập 15 phút (`locked_until`), rồi đếm lại từ đầu. Phản hồi lỗi đăng nhập luôn chung một thông điệp (`401 Invalid credentials`) để không lộ tài khoản tồn tại.
- Đăng ký, đăng nhập, nhập OTP và gửi lại OTP bị giới hạn số lần mỗi phút **theo email**, không theo IP.
- Không có Google OAuth.

### 2.2 Phiên đăng nhập (Stateless Access JWT + Rotating Refresh Session)
- `POST /api/auth/register`: tạo tài khoản với đủ hồ sơ (họ tên, `biological_sex`, `date_of_birth`), `email` và `password`, gửi mã OTP xác thực qua email, cấp phiên đăng nhập.
- `POST /api/auth/session`: đăng nhập, tạo bản ghi `refresh_tokens` (lưu SHA-256 hash), trả Access JWT (HS256, mặc định 15 phút) + HttpOnly cookie `prelude_session`.
- `POST /api/auth/session/tokens`: xoay vòng refresh token: thay hash của token ngay trên bản ghi phiên, token cũ chỉ còn dùng được 30 giây (để tải lại trang giữa lúc làm mới không bị đăng xuất), `expires_at` gốc giữ nguyên để không kéo dài vô hạn, và ID phiên không đổi để access token ở các tab khác vẫn còn hiệu lực.
- `DELETE /api/auth/session`: thu hồi refresh token và xóa cookie.
- `GET /api/auth/me`: trả thông tin tài khoản hiện tại.
- Middleware `RequireAuth` kiểm tra Access JWT, đồng thời kiểm tra phiên trong `refresh_tokens` chưa bị thu hồi và tài khoản không bị `suspended` (thu hồi phiên hoặc khóa tài khoản có hiệu lực ngay lập tức).

### 2.3 Đăng nhập Prelude Studio (authorization code + PKCE, RFC 8252)
- `POST /api/auth/studio/authorizations`: người đang đăng nhập trên web và có `guidelines.view` duyệt Studio, nhận mã dùng một lần có hạn 1 phút (`studio_authorizations`, chỉ lưu SHA-256 hash).
- `POST /api/auth/studio/session`: đổi mã và `code_verifier` lấy phiên. Mã bị hủy ngay ở lần thử đầu tiên, kể cả khi verifier sai.
- `POST /api/auth/studio/refresh`, `POST /api/auth/studio/logout`: như phiên web, nhưng refresh token nằm trong body JSON vì Studio không có cookie.

### 2.4 Xác thực Email bằng OTP
- `POST /api/auth/verify-email`: xác thực mã OTP 6 chữ số (lưu SHA-256 hash trong `verification_codes`, hạn mặc định 5 phút, tối đa 3 lần nhập sai), đánh dấu `email_verified_at`.
- `POST /api/auth/verify-email/resend`: gửi lại mã OTP (có rate-limit), vô hiệu hóa mã cũ chưa dùng.
- Gửi mail qua `platform/mailer` (Resend API qua `net/http` ở production, log ra `slog` ở local). Không bao giờ log mã OTP ở production.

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

## 4. Hồ sơ & Avatar (Private S3 + Imgproxy)
- `PATCH /api/profile`: cập nhật thông tin cơ bản (`first_name`, `middle_name`, `last_name`, `biological_sex`, `date_of_birth`).
- `POST /api/profile/avatar-uploads`: cấp S3 presigned `PUT` URL (AWS SDK v2) tới bucket riêng (`prelude-private`) và `object_key` tạm.
- `PUT /api/profile/avatar`: xác nhận `object_key` thuộc tài khoản hiện tại và lưu `accounts.avatar_path`.
- `GET /api/profile/avatar`: gọi private Imgproxy (ký HMAC-SHA256, đàm phán `AVIF`/`WebP`/`JPEG` theo `Accept`), trả ảnh kèm `Cache-Control: private, no-store`. URL của Imgproxy không bao giờ lộ ra client.
- `DELETE /api/profile/avatar`: xóa `avatar_path`.

## 5. Trợ lý AI (`chat`)
- `POST /api/chat-messages`: cần quyền `guidelines.ask`, tối đa 10 câu mỗi phút cho mỗi tài khoản và 300 KB mỗi lần gửi. Trả lời dạng stream cho `useChat` của `@ai-sdk/react`.
- Mô hình tự tìm trong các hướng dẫn đang có hiệu lực bằng tool `searchGuidelines` và trích dẫn mã đoạn, ví dụ `[k2f9c]`. Khi kết thúc, `messageMetadata.supported` cho biết câu trả lời có dẫn nguồn và chỉ dẫn những đoạn đã tìm thấy hay không.
- Server chỉ đọc phần chữ của người dùng và trợ lý, từ chối tin nhắn `system`, và không lưu hay ghi log hội thoại. Lỗi của nhà cung cấp không được gửi ra trình duyệt.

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
