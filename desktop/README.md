# Prelude Studio (GPUI + PaddleOCR-VL 1.8)

Ứng dụng desktop viết bằng Rust (**GPUI** qua `gpui-kit`) dùng **PaddleOCR-VL 1.8** (`PP-DocLayoutV4` + VLM 0.9B) để trích xuất PDF hướng dẫn của Bộ Y tế thành Markdown, rồi cho người duyệt kiểm tra từng khối (Human-in-the-Loop). Giao diện theo trang `/management` của frontend. Design system của frontend nằm trong `src/theme.rs` (màu, bo góc) và `src/ui.rs` (component dựng trên gpui-kit): màn hình dùng component từ đó, không tự chỉnh kiểu component của gpui-kit.

## Tính năng

- **Duyệt khối ngay trên Markdown:** rê chuột vào một khối sẽ khoanh nó cả trên Markdown lẫn trên trang PDF. Bấm vào khối để chọn, rồi **Sửa**, **Duyệt** hoặc **Bỏ qua** tại chỗ. Bấm một khung trên PDF sẽ cuộn Markdown tới khối đó. Bật "Đồng bộ trang" thì đọc tới đâu, trang PDF lật theo tới đó.
- **Tách `llama-server` Vulkan + `PP-DocLayoutV4` DirectML:** `PP-DocLayoutV4` (bản ONNX) chạy trên GPU qua ONNX Runtime DirectML trong worker Python, tự chuyển sang CPU nếu GPU không dùng được, còn VLM 0.9B (`PaddleOCR-VL-1.8-GGUF`) chạy trên `llama-server.exe` bản Vulkan — tăng tốc GPU trên cả **NVIDIA, AMD lẫn Intel**, chỉ chiếm ~2 GB VRAM và không cần cài gói CUDA nặng.
- **Tối ưu giao diện GPUI & lật trang:** danh sách khối Markdown và thẻ khối dùng virtualized list (`ListState`), cache kết quả kiểm tra lâm sàng, cache trang PDF đã render và nạp trước trang kế tiếp.
- **Kiểm tra lâm sàng:** cảnh báo glyph font cũ (`ƣ`), ký hiệu độ `°` bị đọc thành số `0`, và bảng có ô gộp.
- **Nắn trang cong, nghiêng (`PP-DocLayoutV4`):** bật trong menu ở cuối thanh bên, hoặc dùng **Phân tích lại trang hiện tại (chỉnh biến dạng + DPI cao)** trong menu `⋯` cho trang chụp nghiêng/bảng phức tạp.
- **Lưu Markdown:** ghép các khối, bỏ các khối đã bị bỏ qua.

## Cài cho người dùng

Gửi file `PreludeStudio-Setup-<version>.exe` (xem phần "Đóng gói" bên dưới). Máy cài cần:

| Yêu cầu | Ghi chú |
|---|---|
| Windows 10 (1903) trở lên, x64 | **Không cần cài sẵn Python.** |
| Internet ở lần mở đầu | Để tự tải `uv`, Python 3.12 độc lập, các gói PaddleOCR và model PaddleOCR-VL 1.8. |
| GPU hỗ trợ Vulkan (khuyên dùng) | VLM chạy qua `llama-server.exe` (Vulkan) nên card NVIDIA, AMD hay Intel đều tăng tốc được (~2 GB VRAM). |

Bộ cài cài cho từng user, không cần quyền admin, vào `%LOCALAPPDATA%\Programs\Prelude Studio`.

Lần đầu mở, app tự làm các bước sau. Tiến độ hiện ở cuối thanh bên.

1. Dùng `uv` (tự tải vào `%LOCALAPPDATA%\Prelude Studio\tools\uv.exe` nếu máy chưa có) để tải Python 3.12 độc lập vào `%LOCALAPPDATA%\Prelude Studio\python`.
2. Tạo môi trường riêng ở `%LOCALAPPDATA%\Prelude Studio\venv`, rồi cài lockfile duy nhất `ocr-worker/locks/py3.12.txt` (~150 MB).
3. Tải `PaddleOCR-VL-1.8-GGUF` và `PP-DocLayoutV4_onnx` vào `%USERPROFILE%\.paddlex\official_models` (`llama-server.exe` Vulkan đã được đóng gói sẵn trong thư mục cài đặt `{app}\llama\`; khi chạy `cargo run` lúc dev thì app tự tải về `%LOCALAPPDATA%\Prelude Studio\tools\llama\`).

Gỡ cài đặt sẽ xóa luôn `%LOCALAPPDATA%\Prelude Studio`. Model ở `%USERPROFILE%\.paddlex` được giữ lại để các lần cài lại không phải tải lại model.

**SmartScreen:** bản cài chưa được ký số, nên lần đầu chạy Windows sẽ hiện "Windows đã bảo vệ máy tính của bạn". Bấm **More info → Run anyway** để tiếp tục.

## Đăng nhập

Studio bắt buộc đăng nhập: chưa có phiên thì chỉ hiện màn hình đăng nhập. Bấm **Đăng nhập**, Studio mở trình duyệt tới trang `/studio/authorize` của Prelude, bạn đăng nhập (Google hoặc mật khẩu) rồi bấm **Continue**. Tài khoản cần quyền `guidelines.view`. Studio chỉ lưu refresh token, trong Windows Credential Manager (mục "Prelude Studio"). Gỡ cài đặt không xóa mục này, nên hãy **Đăng xuất** trước (menu ở cuối thanh bên).

Khi khởi động lại, Studio tự đăng nhập bằng phiên đã lưu; việc này cần kết nối tới máy chủ. **Đăng xuất** đóng luôn tài liệu đang mở.

## Bản nháp chung

1. Trích xuất PDF, rồi bấm **Tải lên** ở góc trên bên phải và chọn quyết định chứa PDF đó. Quyết định phải được thêm trước ở trang **Guidelines** trên web. Mỗi quyết định chỉ có một bản nháp.
2. Từ lúc đó, mỗi lần **Sửa**, **Duyệt** hoặc **Bỏ qua** được lưu ngay vào bản nháp. Sửa chữ của một khối đã duyệt thì khối đó phải duyệt lại.
3. Với khối tiêu đề, chọn đúng **Cấp**: cấp 1 là tên bệnh hoặc kỹ thuật, cấp 2 trở xuống là các mục của nó. Hệ thống chia tài liệu để tìm kiếm theo các cấp này.
4. Người khác mở cùng bản nháp ở mục **Bản nháp chung** của thanh bên. Nếu hai người sửa cùng một khối, người lưu sau sẽ thấy bản của người trước để so lại; không ai bị ghi đè.

Khi mọi khối đã được duyệt hoặc bỏ qua, mở quyết định đó trên web để xem cách chia, chốt bản duyệt rồi xuất bản. Bản đã chốt không còn trong danh sách của Studio, trừ khi được mở lại trên web.

Có thể gửi làm nhiều lần: trích xuất thêm trang khác rồi bấm **Tải lên N khối mới**. Trang đã có trong bản nháp được giữ nguyên. PDF của bản nháp được lưu tạm ở `%LOCALAPPDATA%\Prelude Studio\drafts`.

## Phát triển

```powershell
cd desktop
cargo run -- "E:\đường\dẫn\tài-liệu.pdf"   # đường dẫn PDF là tùy chọn
```

- App dùng `ocr-worker/.venv` nếu thư mục này đã có. Nếu không, app tạo môi trường ở `%LOCALAPPDATA%\Prelude Studio\venv` như bản đã cài.
- `PADDLE_PYTHON` trỏ tới một Python có sẵn các gói trong `ocr-worker/requirements.txt`, dùng thay cho cả hai.
- Bản debug (`cargo run`) đăng nhập vào `http://localhost:3000` của `make dev`; bản release và bộ cài dùng bản production. `PRELUDE_URL` đổi máy chủ cho cả hai.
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
- `build-installer.ps1` tự tải bản `llama-server` Vulkan đã ghim, lọc bỏ các tool CLI không dùng và đóng gói vào `{app}\llama\` (chạy giống hệt trên máy cục bộ và GitHub Actions).

### Cập nhật PaddleOCR-VL

Sửa phiên bản trong `ocr-worker/requirements.txt`, rồi tạo lại lockfile Python 3.12 bằng `uv`:

```powershell
cd desktop/ocr-worker
uv pip compile requirements.txt --python-version 3.12 --python-platform x86_64-pc-windows-msvc --only-binary :all: --no-header -o locks/py3.12.txt
```
