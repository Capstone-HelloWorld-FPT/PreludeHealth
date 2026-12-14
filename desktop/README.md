# Prelude Studio (GPUI + MinerU)

Ứng dụng desktop viết bằng Rust (**GPUI** qua `gpui-kit`) dùng **MinerU 4.3** để trích xuất PDF hướng dẫn của Bộ Y tế thành Markdown, rồi cho người duyệt kiểm tra từng khối (Human-in-the-Loop). Giao diện theo trang `/management` của frontend.

## Tính năng

- **Duyệt khối ngay trên Markdown:** giống chế độ trace của `mineru-kit webui`. Rê chuột vào một khối sẽ khoanh nó cả trên Markdown lẫn trên trang PDF. Bấm vào khối để chọn, rồi **Sửa**, **Duyệt** hoặc **Bỏ qua** tại chỗ. Bấm một khung trên PDF sẽ cuộn Markdown tới khối đó. Bật "Đồng bộ trang" thì đọc tới đâu, trang PDF lật theo tới đó.
- **Đọc lại bằng OCR khi lớp chữ PDF bị lỗi font:** ở chế độ OCR `auto`, trang nào có lớp chữ hỏng (quá nhiều từ không có nguyên âm) sẽ được đọc lại bằng OCR.
- **Kiểm tra lâm sàng:** cảnh báo glyph font cũ (`ƣ`), ký hiệu độ `°` bị đọc thành số `0`, và bảng có ô gộp.
- **Phân tích lại một trang bằng MinerU Advanced** (VLM 1.2B): dùng cho bảng phức tạp. Nằm trong menu `⋯`.
- **Lưu Markdown:** ghép các khối, bỏ các khối đã bị bỏ qua.

## Cài cho người dùng

Gửi file `PreludeStudio-Setup-<version>.exe` (xem phần "Đóng gói" bên dưới). Máy cài cần:

| Yêu cầu | Ghi chú |
|---|---|
| Windows 10 (1903) trở lên, x64 | |
| **Python 3.11–3.14** | Nên dùng 3.12 từ python.org, chọn "Add python.exe to PATH". **Nếu máy chưa có, bộ cài sẽ từ chối cài** và gợi ý trang tải Python. |
| Internet ở lần mở đầu | Để tải khoảng 650 MB gói Python và 2 GB model. |
| GPU hỗ trợ DirectX 12 (khuyên dùng) | MinerU chạy GPU qua DirectML, nên card NVIDIA, AMD hay Intel đều dùng được. Không có GPU thì vẫn chạy, nhưng chậm. |

Bộ cài cài cho từng user, không cần quyền admin, vào `%LOCALAPPDATA%\Programs\Prelude Studio`.

Lần đầu mở, app tự làm các bước sau. Tiến độ hiện ở cuối thanh bên.

1. Tìm một Python được hỗ trợ: dùng launcher `py -3.12`, `-3.13`, `-3.11`, `-3.14`, rồi tới `python` trên PATH. Bản `python.exe` giả của Microsoft Store không được tính.
2. Tạo môi trường riêng ở `%LOCALAPPDATA%\Prelude Studio\venv`, rồi cài đúng các gói trong `ocr-worker/locks/py3.X.txt`. Dùng `uv` nếu máy có (nhanh hơn), không thì dùng `pip`.
3. Tải model MinerU vào `%USERPROFILE%\.mineru\models`.

Gỡ cài đặt sẽ xóa luôn `%LOCALAPPDATA%\Prelude Studio`. Model ở `%USERPROFILE%\.mineru` được giữ lại, vì các công cụ MinerU khác có thể đang dùng chung.

**SmartScreen:** bản cài chưa được ký số, nên lần đầu chạy Windows sẽ hiện "Windows đã bảo vệ máy tính của bạn". Bấm **More info → Run anyway** để tiếp tục.

## Đăng nhập

Bấm **Đăng nhập** ở thanh bên: Studio mở trình duyệt tới trang `/studio/authorize` của Prelude, bạn đăng nhập (Google hoặc mật khẩu) rồi bấm **Continue**. Tài khoản cần quyền `guidelines.view`. Studio chỉ lưu refresh token, trong Windows Credential Manager (mục "Prelude Studio"). Gỡ cài đặt không xóa mục này, nên hãy **Đăng xuất** trước (menu ở cuối thanh bên).

Chưa đăng nhập vẫn trích xuất và lưu Markdown được như trước.

## Bản nháp chung

1. Trích xuất PDF, rồi bấm **Gửi lên** và chọn quyết định chứa PDF đó. Quyết định phải được thêm trước ở trang **Guidelines** trên web. Mỗi quyết định chỉ có một bản nháp.
2. Từ lúc đó, mỗi lần **Sửa**, **Duyệt** hoặc **Bỏ qua** được lưu ngay vào bản nháp. Sửa chữ của một khối đã duyệt thì khối đó phải duyệt lại.
3. Với khối tiêu đề, chọn đúng **Cấp**: cấp 1 là tên bệnh hoặc kỹ thuật, cấp 2 trở xuống là các mục của nó. Hệ thống chia tài liệu để tìm kiếm theo các cấp này.
4. Người khác mở cùng bản nháp ở mục **Bản nháp chung** của thanh bên. Nếu hai người sửa cùng một khối, người lưu sau sẽ thấy bản của người trước để so lại; không ai bị ghi đè.

Khi mọi khối đã được duyệt hoặc bỏ qua, mở quyết định đó trên web để xem cách chia, chốt bản duyệt rồi xuất bản. Bản đã chốt không còn trong danh sách của Studio, trừ khi được mở lại trên web.

Có thể gửi làm nhiều lần: trích xuất thêm trang khác rồi bấm **Gửi N khối mới**. Trang đã có trong bản nháp được giữ nguyên. PDF của bản nháp được lưu tạm ở `%LOCALAPPDATA%\Prelude Studio\drafts`.

## Phát triển

```powershell
cd desktop
cargo run -- "E:\đường\dẫn\tài-liệu.pdf"   # đường dẫn PDF là tùy chọn
```

- App dùng `ocr-worker/.venv` nếu thư mục này đã có (checkout cũ). Nếu không, app tạo môi trường ở `%LOCALAPPDATA%` như bản đã cài.
- `MINERU_PYTHON` trỏ tới một Python có sẵn MinerU, dùng thay cho cả hai.
- `PRELUDE_URL` đổi máy chủ để đăng nhập, ví dụ `http://localhost:3000` khi chạy `make dev`. Mặc định là bản production.
- Kiểm tra: `cargo fmt`, `cargo clippy --all-targets -- -D warnings` và `cargo test`.

### Đóng gói

```powershell
winget install JRSoftware.InnoSetup      # một lần
powershell -ExecutionPolicy Bypass -File desktop\scripts\build-installer.ps1
```

Kết quả nằm ở `desktop/target/installer/PreludeStudio-Setup-<version>.exe`, với `<version>` lấy từ `Cargo.toml`.

- Bản release link tĩnh C runtime (`.cargo/config.toml`), nên không cần VC++ Redistributable.
- Bản release không mở cửa sổ console, và các tiến trình Python con chạy ẩn.
- Icon (`assets/brand/app.ico`, lấy từ `frontend/public/icon-512.png`) được nhúng vào file `.exe` qua `build.rs`.

### Cập nhật MinerU

Sửa phiên bản trong `ocr-worker/requirements.txt`, rồi tạo lại lockfile cho cả 4 phiên bản Python bằng lệnh ghi trong file đó. Lockfile chỉ dùng wheel có sẵn (riêng `jieba` là mã nguồn thuần Python), để máy người dùng không phải biên dịch gì.
