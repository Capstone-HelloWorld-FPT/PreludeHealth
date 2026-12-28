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
- **AI**: Chat dùng Grafana AI SDK, vector của hướng dẫn gọi thẳng `/embeddings` bằng `net/http` (xem ADR-10).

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
- **Quyết định**: Slice `chat` dùng `github.com/grafana/ai-sdk` với provider `openai-compatible` để gọi mô hình, chạy tool và stream về trình duyệt. SDK này không có embedding, nên `guidelines.Embedder` gọi thẳng `/embeddings` bằng `net/http`.
- **Lý do**: SDK nói đúng giao thức của `@ai-sdk/react` và được test với đúng phiên bản web đang dùng, nên không phải tự viết lớp chuyển đổi SSE.
- **Hệ quả**: SDK còn ở bản alpha nên ghim phiên bản, và chạy lại `internal/api/chat_test.go` khi nâng cấp. Bản đầu giữ đơn giản: không có mô hình sàng lọc câu hỏi như backend Rust, phạm vi trả lời do prompt quy định.
