# Port: hợp đồng API, API giả và chỗ nối giữa các luồng

Folder này để các bên làm song song. Khi luồng thật xong thì nối vào, phần giả bỏ đi.

| Bạn làm | Dùng |
|---|---|
| Frontend, mobile | `contract/` và `mock/` |
| Backend | `contract/` để biết phải trả gì, `*.rs` khi cần một luồng chưa xong |

Hợp đồng là **bản nháp** tới khi frontend và mobile đã đọc. Thấy thiếu hoặc khó dùng thì báo ngay, sửa lúc này rẻ nhất.

## Frontend và mobile

Cần Node 20 trở lên, không cần cài gì thêm.

```bash
node backend/port/mock/server.mjs             # http://localhost:8000
PORT=8010 node backend/port/mock/server.mjs   # cổng khác
```

- Mở địa chỉ đó bằng trình duyệt để xem mọi API: ai gọi được, gửi gì, nhận gì, lỗi nào.
- `/openapi.json` là một file OpenAPI 3.1 gộp, dùng cho Postman hoặc công cụ sinh code.
- Frontend đã trỏ sẵn vào cổng 8000 nên không phải sửa gì. Tắt backend thật trước khi chạy.
- Điện thoại thật thì dùng địa chỉ IP của máy tính. Máy ảo Android dùng `http://10.0.2.2:8000`.

**Xem một trường hợp lỗi:** gửi header `Prefer: code=409, example=slot_full`, hoặc thêm `?__code=409&__example=slot_full` vào đường dẫn.

**Đăng nhập:** email và mật khẩu nào cũng được. `doctor@example.test` thì `/api/me/roles` trả vai trò `doctor`; cũng vậy với `patient`, `caregiver`, `receptionist`, `therapist`, `curator`, `admin`.

**API giả không làm:** không lưu gì (tạo xong gọi danh sách vẫn thấy ví dụ cũ), không kiểm quyền theo vai trò, chỉ kiểm thiếu hoặc thừa trường ngoài cùng. Backend thật kiểm nhiều hơn.

### Quy ước chung

- `x-status: live` là backend đã có. `mock` là chưa có, còn có thể đổi.
- Giờ là UTC dạng `2027-01-05T02:00:00Z`, ngày là `2027-01-05`. Hiển thị theo giờ Việt Nam.
- Danh sách dài có `next_cursor`; gửi lại bằng `?cursor=`. `null` là hết.
- `client_key`: ứng dụng tạo một UUID cho mỗi lần bấm nút, gửi lại thì giữ nguyên. Backend chỉ làm một lần.
- Lần gọi tự động, như tải lại thông báo mỗi phút, gửi kèm header `X-Background: true` để không bị tính là người dùng đang thao tác.
- Gửi lại đúng lệnh PUT cũ thì nhận kết quả như lần đầu, không làm lại việc đó. `409` chỉ khi nội dung khác với lần trước hoặc sai trạng thái. Vì vậy mất mạng giữa chừng thì cứ gửi lại.
- `422` có `errors` theo tên trường. `409` có `code`: chọn câu hiển thị theo `code`, không theo `message`.
- Đăng nhập là `POST /api/auth/session`, làm mới là `POST /api/auth/session/tokens`, đăng xuất là `DELETE /api/auth/session`. Ba đường dẫn cũ (`/login`, `/refresh`, `/logout`) còn chạy tới khi web và mobile chuyển xong; API đánh dấu `deprecated` thì đừng dùng cho code mới.
- `401` thì làm mới phiên một lần rồi thử lại. `403` là không có quyền; `403` có `code: session_locked` là máy của nhân viên đã khóa màn hình, phải nhập lại mật khẩu (`POST /api/auth/session/password-confirmations`), làm mới phiên không mở được. `404` là không có hoặc không được biết là có.
- Ẩn nút theo `/api/me/roles` chỉ để giao diện gọn. Quyền thật do backend quyết ở từng lần gọi.

`x-roles` ghi ai gọi được. Ngoài tên vai trò còn có người theo quan hệ: `main_doctor` bác sĩ chính, `covering_doctor` khám thay, `duty_doctor` đang giữ cảnh báo, `covering_therapist` tập thay, `representative` người đại diện, `second_approver` người duyệt thứ hai, `reporter` người lập phiếu, `any` đã đăng nhập, `public` không cần đăng nhập, `assistant` máy chủ phần AI.

## Backend

Mỗi file `.rs` ở đây là một port: một trait, dữ liệu trao đổi, và một bản giả. Mã việc ở dòng đầu file là việc phải nối bản thật.

| Port | Trả lời câu hỏi |
|---|---|
| `settings` | Con số phòng khám đã chốt là bao nhiêu; Trưởng khoa đang chọn gì? |
| `deadlines` | Hạn rơi vào ngày nào, sau khi trừ ngày nghỉ? |
| `heads` | Ai đang là Trưởng khoa, ai duyệt thứ hai? |
| `files` | Tệp này dùng được chưa? |
| `shifts` | Khung giờ còn chỗ không, người này có đang trong ca không, các khung trống sắp tới? |
| `consents` | Người bệnh có đồng ý mục đích này không? |
| `decision_makers` | Ai được quyết việc điều trị? |
| `care` | Người này đang phụ trách người bệnh với tư cách gì? |
| `examinations` | Lần khám mới nhất cho phép lập lộ trình không? |
| `exercise_fit` | Bài nào phù hợp? |
| `suggestions` | AI đề xuất bài nào? |
| `roadmaps` | Lộ trình đang dùng là gì; tạm dừng, yêu cầu xem lại, kiểm lại sau khi khám |
| `treatment_consents` | Đã đồng ý điều trị chưa? |
| `bookings` | Hủy các buổi sắp tới; lịch nào bị ảnh hưởng khi đổi ca; nhờ lễ tân gọi xếp lại |
| `alerts` | Tạo cảnh báo; bài này có bị khóa không? |
| `caregivers` | Người nhà được xem nhóm này không? |
| `notices` | Gửi thông báo, SMS |

### Dùng port của luồng khác

```rust
use crate::port::consents::{Consents, Purpose};

pub async fn store(consents: Inject<dyn Consents>) -> laravel::Result<Created<Value>> {
    if !consents.allows(patient_id, Purpose::ExerciseVideo).await? {
        return Err(Refusal::new("consent_required", "The patient hasn't agreed to this.").into());
    }
    // ...
}
```

Trong test, đưa bản giả của mình vào rồi gọi API như bình thường:

```rust
let consents = Arc::new(FakeConsents::default());
app.swap_as(Arc::clone(&consents) as Arc<dyn Consents>);
consents.agreed.set(vec![(patient.id, Purpose::ExerciseVideo)]);
```

Làm đúng cách này thì test không hỏng khi người khác nối bản thật.

Bản giả mặc định trả lời "không": chưa ai đồng ý, chưa ai phụ trách ai, chưa có con số nào. Riêng `deadlines` coi như phòng khám không nghỉ ngày nào. Test phải tự cấp từng quyền, nên quên kiểm quyền thì lộ ra ngay. Bản giả không được hoàn tác khi transaction bị hủy.

### Nối bản thật

Làm trong việc ghi ở dòng đầu file port:

1. Viết struct thật trong `src/services/`, `impl` trait đó, và đánh dấu hàm tạo bằng `#[singleton(as = dyn Consents)]`.
2. Xóa hàm `#[singleton(...)]` ở cuối file port. Quên xóa thì ứng dụng không khởi động. Giữ struct giả vì test của luồng khác vẫn dùng.
3. Viết test cho từng lời hứa trong chú thích của trait, chạy với bản thật.
4. Tìm các luồng đang dùng port này (`grep -r "dyn Consents" src`). Với mỗi luồng, thêm ít nhất một test chạy qua bản thật.
5. Đổi API của việc đó thành `live` trong `contract/`.

Bản giả chỉ chạy khi `APP_ENV` là `local` hoặc `testing`. Ở nơi khác, API cần nó trả lỗi 500, các API còn lại vẫn chạy.

### Tránh sửa cùng một file

- Mỗi luồng có file riêng: `contract/<luồng>.json`, `src/routes/<luồng>.rs`, handler, service, test. File route đã tạo và nối sẵn, chỉ việc viết vào. Mọi route trong đó đều cần đăng nhập; route công khai thì thêm ở đầu `src/routes/api.rs`.
- Dòng `mod` của handler, service xếp theo thứ tự chữ cái, không thêm hết vào cuối.
- Migration đặt tên theo ngày giờ tạo, không lấy số kế tiếp. Migration đã lên `main` thì không sửa.
- Cần thêm hàm vào port của người khác thì hỏi người giữ việc đó và gộp riêng một thay đổi nhỏ trước.

## Sửa hợp đồng

Sửa thẳng file trong `contract/`. Kiểu dùng ở nhiều luồng nằm trong `shared.json`. Đổi API đang `live` thì phải báo frontend và mobile trước khi gộp. `cargo test --test contract` kiểm:

- tham chiếu đúng, ví dụ khớp kiểu, không có API hoặc tên kiểu bị trùng;
- mỗi API thuộc một việc có trong `tasks.md`; việc đã đóng thì API phải là `live`;
- danh sách API `live` đúng bằng danh sách API ứng dụng đang phục vụ, và API `live` nhận, trả đúng như mô tả (trừ API cần kho tệp, Google hoặc mã gửi qua email);
- lễ tân và quản trị không nhận trường dữ liệu chuyên môn nào.
