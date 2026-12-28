# Danh sách việc backend

`[ ]` chưa làm, `[/]` đang làm, `[~]` chờ review, `[x]` xong. Hành vi của từng việc nằm ở mục cùng mã trong `spec.md`, các quy tắc nằm trong `rules.tsv`.

Một việc chỉ được ghi `[x]` khi:

1. Mọi quy tắc của việc đó trong `rules.tsv` là `done` và có tên test.
2. Có test cho ca đúng, ca không có quyền, ca dữ liệu sai, và ca ghi nhật ký lỗi nếu thao tác có ghi nhật ký.
3. `./harness/verify.sh --ticket <mã việc>` chạy xong không lỗi.
4. Một người khác đã review.
5. API của việc đó là `live` trong hợp đồng, và port của việc đó đã nối bản thật.
6. Port thuộc việc *đứng trước* thì test phải chạy với bản thật. Port thuộc việc *đứng sau* thì đóng được với bản giả; khi nối bản thật, việc đứng sau test lại các luồng đang dùng port đó.

Mỗi quy tắc thuộc về việc *hoàn tất* nó. Việc đứng trước vẫn làm phần của mình theo `spec.md`.

"Cần trước" là thứ tự để *đóng* việc. Có thể *bắt đầu* sớm hơn bằng bản giả trong `../port/`. Riêng BE-02 (nhật ký) mọi việc dùng trực tiếp nên không có bản giả; phần mã hóa của BE-05 cũng vậy. Độ khó: SMALL là vài file; MEDIUM là một luồng gọn; COMPLEX là có phân quyền, nhiều bước cùng lúc, hoặc ảnh hưởng an toàn người bệnh.

## Nền tảng

- [~] `BE-01`: Spec và harness cho backend (SMALL)
- [~] `BE-02`: Nhật ký đi cùng thao tác, gửi lại không trùng (COMPLEX). Cần trước: BE-01
- [ ] `BE-03`: Cấu hình có phiên bản, thiếu số thì khóa chức năng (MEDIUM). Cần trước: BE-04
- [/] `BE-04`: Vai trò, Trưởng khoa, ủy quyền, người duyệt thứ hai (COMPLEX). Cần trước: BE-05
- [ ] `BE-05`: Mã hóa, mật khẩu, file (COMPLEX). Cần trước: BE-02

## Thiết lập, tài khoản, đăng ký

- [ ] `BE-06`: Thông tin phòng khám, danh mục kỹ thuật, dấu hiệu dừng tập (MEDIUM). Cần trước: BE-03
- [ ] `BE-07`: Nhân sự và đăng ký hành nghề (COMPLEX). Cần trước: BE-04
- [ ] `BE-08`: Ca làm và khung giờ (COMPLEX). Cần trước: BE-06, BE-07, BE-44
- [ ] `BE-09`: Kích hoạt, đăng nhập, quên mật khẩu (COMPLEX). Cần trước: BE-07, BE-43
- [ ] `BE-10`: Hồ sơ hành chính người bệnh (MEDIUM). Cần trước: BE-04
- [ ] `BE-11`: Hồ sơ cấp cứu (MEDIUM). Cần trước: BE-03, BE-10
- [ ] `BE-12`: Năm mục đích đồng ý (COMPLEX). Cần trước: BE-09, BE-10
- [ ] `BE-13`: Khả năng tự quyết và người đại diện (COMPLEX). Cần trước: BE-12, BE-17
- [ ] `BE-14`: Tài khoản người bệnh và người đại diện (MEDIUM). Cần trước: BE-13
- [ ] `BE-15`: Gán bác sĩ chính, mở đợt, danh sách chờ (COMPLEX). Cần trước: BE-08, BE-10
- [ ] `BE-16`: Đổi bác sĩ chính (COMPLEX). Cần trước: BE-15

## Khám và lộ trình

- [ ] `BE-17`: Quyền xem hồ sơ và mở màn khám (COMPLEX). Cần trước: BE-15
- [ ] `BE-18`: Lần khám, giai đoạn, mục tiêu (COMPLEX). Cần trước: BE-13
- [ ] `BE-19`: Chỉ định lượng giá và chấm điểm (MEDIUM). Cần trước: BE-18
- [ ] `BE-20`: Đột quỵ cấp và đủ điều kiện ngoại trú (COMPLEX). Cần trước: BE-18
- [ ] `BE-21`: Xếp nhóm bài tập (COMPLEX). Cần trước: BE-18
- [ ] `BE-22`: Tạo bản nháp lộ trình (COMPLEX). Cần trước: BE-19, BE-20, BE-21
- [ ] `BE-23`: Duyệt lộ trình (COMPLEX). Cần trước: BE-22
- [ ] `BE-24`: Đồng ý điều trị (MEDIUM). Cần trước: BE-23
- [ ] `BE-25`: Cập nhật lộ trình khi thể trạng đổi, khóa bài (COMPLEX). Cần trước: BE-23
- [ ] `BE-26`: Đề nghị của KTV (MEDIUM). Cần trước: BE-25, BE-27

## Tập, lịch, theo dõi, đóng đợt

- [ ] `BE-27`: Chỉ định trị liệu, xếp và đổi KTV (COMPLEX). Cần trước: BE-23
- [ ] `BE-28`: Tái khám và khám thay (COMPLEX). Cần trước: BE-16, BE-18
- [ ] `BE-29`: Đổi và hủy lịch (MEDIUM). Cần trước: BE-27, BE-28
- [ ] `BE-30`: Buổi tập tại phòng khám (COMPLEX). Cần trước: BE-24, BE-29, BE-33
- [ ] `BE-31`: Phiếu sự cố (SMALL). Cần trước: BE-30
- [ ] `BE-32`: Tập tại nhà (COMPLEX). Cần trước: BE-24, BE-29, BE-33
- [ ] `BE-33`: Cảnh báo (COMPLEX). Cần trước: BE-08, BE-11, BE-25, BE-37
- [ ] `BE-34`: Đang nằm viện, người bệnh đã mất (MEDIUM). Cần trước: BE-30, BE-32
- [ ] `BE-35`: Vắng buổi và mất liên lạc (COMPLEX). Cần trước: BE-34
- [ ] `BE-36`: Đóng đợt và đợt tiếp theo (COMPLEX). Cần trước: BE-35
- [ ] `BE-37`: Liên kết người nhà (MEDIUM). Cần trước: BE-14
- [ ] `BE-38`: Quyền người nhà và quyền xem của người bệnh (COMPLEX). Cần trước: BE-36

## Giao tiếp và sự cố

- [ ] `BE-39`: Giao tiếp với phần AI và tài liệu (MEDIUM). Cần trước: BE-38
- [ ] `BE-40`: Sự cố và nhập bù (COMPLEX). Cần trước: BE-36
- [ ] `BE-41`: Gói dự phòng, sao lưu và khôi phục (MEDIUM). Cần trước: BE-40
- [ ] `BE-42`: Cho nhân sự nghỉ (MEDIUM). Cần trước: BE-36
- [ ] `BE-43`: Gửi thông báo trong ứng dụng và SMS (MEDIUM). Cần trước: BE-02

## Lịch nghỉ, điều khoản, quyền dữ liệu

- [ ] `BE-44`: Lịch nghỉ và cách tính hạn (MEDIUM). Cần trước: BE-03
- [ ] `BE-45`: Đăng điều khoản, báo trước 15 ngày, hỏi lại (MEDIUM). Cần trước: BE-09, BE-43
- [ ] `BE-46`: Khóa tài khoản vi phạm (SMALL). Cần trước: BE-09, BE-43
- [ ] `BE-47`: Khiếu nại (MEDIUM). Cần trước: BE-43, BE-44
- [ ] `BE-48`: Yêu cầu về dữ liệu (MEDIUM). Cần trước: BE-12, BE-44
- [ ] `BE-49`: Lộ dữ liệu (SMALL). Cần trước: BE-04, BE-43

## Tài liệu và trợ lý

- [/] `BE-50`: Thư viện hướng dẫn, trợ lý hỏi đáp và Prelude Studio (COMPLEX). Xem ADR-16
