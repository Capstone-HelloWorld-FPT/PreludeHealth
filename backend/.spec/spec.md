# Đặc tả Backend PreludeHealth (Go — Permission-Based Auth)

Tài liệu này là đặc tả chuẩn cho `backend/` sau khi chuyển hoàn toàn sang **Permission-Based Auth System (RBAC + PBAC động)** trên nền tảng Go (Huma v2 + `net/http` + Ent + Goose + CloudWeGo Eino).

## 1. Kiến trúc tổng thể (Agent-First Vertical Slice)

- **HTTP & OpenAPI 3.1**: Huma v2 (`humago` trên Go stdlib `net/http.ServeMux`). TypeScript client SDK được sinh trực tiếp từ `go run ./cmd/openapi`.
- **ORM & Migration**: Ent (`ent/schema/`) + SQL migrations có phiên bản (`ent/migrate/migrations/`), sinh từ schema bằng `go run ./cmd/migration <tên>` và chạy bằng Goose nhúng trong binary (`server -migrate`).
- **Cấu trúc mã nguồn**: Vertical Slice Architecture (`internal/platform/` tối giản + `internal/features/<slice>/` colocate endpoint, logic, DTO và test).
- **AI**: CloudWeGo Eino (`openai` / OpenAI-compatible) + wrapper Vercel AI SDK UI Message Stream Protocol (`x-vercel-ai-ui-message-stream: v1`).

## 2. Hệ thống xác thực (Authentication)

### 2.1 Tài khoản & Mật khẩu
- Bảng: `accounts`, `refresh_tokens`, `verification_codes`.
- Đăng nhập bằng `email` + `password` (chỉ dùng email, không dùng số điện thoại).
- Mật khẩu băm bằng **Argon2id** (PHC format, salt ngẫu nhiên 16 byte mỗi tài khoản). Không giữ fallback legacy bcrypt.
- Sai mật khẩu **5 lần liên tiếp**: khóa đăng nhập 15 phút (`locked_until`). Phản hồi lỗi đăng nhập luôn chung một thông điệp (`401 Invalid credentials`) để không lộ tài khoản tồn tại.
- Không có Google OAuth.

### 2.2 Phiên đăng nhập (Stateless Access JWT + Rotating Refresh Session)
- `POST /api/auth/register`: tạo tài khoản bằng `email` + `password`, gửi mã OTP xác thực qua email, cấp phiên đăng nhập.
- `POST /api/auth/session`: đăng nhập, tạo bản ghi `refresh_tokens` (lưu SHA-256 hash), trả Access JWT (HS256, mặc định 15 phút) + HttpOnly cookie `prelude_refresh_token`.
- `POST /api/auth/session/tokens`: xoay vòng refresh token: thay hash của token ngay trên bản ghi phiên, nên token cũ hết dùng được, `expires_at` gốc giữ nguyên để không kéo dài vô hạn, và ID phiên không đổi để access token ở các tab khác vẫn còn hiệu lực.
- `DELETE /api/auth/session`: thu hồi refresh token và xóa cookie.
- `GET /api/auth/me`: trả thông tin tài khoản hiện tại.
- Middleware `RequireAuth` kiểm tra Access JWT, đồng thời kiểm tra phiên trong `refresh_tokens` chưa bị thu hồi và tài khoản không bị `suspended` (thu hồi phiên hoặc khóa tài khoản có hiệu lực ngay lập tức).

### 2.3 Xác thực Email bằng OTP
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
- `POST /api/profile/avatar-uploads`: cấp S3 presigned `PUT` URL (AWS SigV4 thuần Go) tới bucket riêng (`prelude-private`) và `object_key` tạm.
- `PUT /api/profile/avatar`: xác nhận `object_key` thuộc tài khoản hiện tại và lưu `accounts.avatar_path`.
- `GET /api/profile/avatar`: gọi private Imgproxy (ký HMAC-SHA256, đàm phán `AVIF`/`WebP`/`JPEG` theo `Accept`), trả ảnh kèm `Cache-Control: private, no-store`. URL của Imgproxy không bao giờ lộ ra client.
- `DELETE /api/profile/avatar`: xóa `avatar_path`.

## 5. Trợ lý AI (Eino + Vercel AI SDK)
- `POST /api/assistant/complete`: completion JSON không stream qua Eino (`ChatModel.Generate`).
- `POST /api/assistant/chat`: streaming SSE theo giao thức **Vercel AI SDK UI Message Stream Protocol v1** (`x-vercel-ai-ui-message-stream: v1`), tương thích trực tiếp với `@ai-sdk/react` (`useChat`).
