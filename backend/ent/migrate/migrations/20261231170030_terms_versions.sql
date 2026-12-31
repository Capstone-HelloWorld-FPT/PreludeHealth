-- +goose Up
-- create "terms_versions" table
CREATE TABLE "terms_versions" ("id" uuid NOT NULL, "version_no" bigint NOT NULL, "content" text NOT NULL, "changes" text NULL, "effective_on" date NOT NULL, "created_at" timestamptz NOT NULL, "published_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "terms_versions_accounts_publisher" FOREIGN KEY ("published_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "termsversion_version_no" to table: "terms_versions"
CREATE UNIQUE INDEX "termsversion_version_no" ON "terms_versions" ("version_no");
-- The text that /terms showed before versions were stored. Accounts accepted it as version 1.
INSERT INTO "terms_versions" ("id", "version_no", "content", "effective_on", "created_at")
VALUES (gen_random_uuid(), 1, 'Tài khoản
Người bệnh nhận tài khoản từ phòng khám. Người nhà tự đăng ký bằng mã mời của người bệnh. Mỗi người dùng tài khoản của chính mình và không đưa mật khẩu, mã xác minh hay mã mời cho người không liên quan.

Thông tin trong ứng dụng
Ứng dụng không thay thế việc khám và chỉ định của bác sĩ. Khi có dấu hiệu nguy hiểm, hãy gọi 113 hoặc đến cơ sở y tế gần nhất.

Dữ liệu sức khỏe
Đồng ý điều khoản này không có nghĩa là đồng ý cho dùng dữ liệu sức khỏe vào mục đích khác. Phòng khám hỏi riêng từng mục đích.

Khi không đồng ý
Bạn vẫn được khám và điều trị như bình thường mà không cần dùng ứng dụng.', '2026-12-31', '2026-12-31 00:00:00+07');

-- +goose Down
-- reverse: create index "termsversion_version_no" to table: "terms_versions"
DROP INDEX "termsversion_version_no";
-- reverse: create "terms_versions" table
DROP TABLE "terms_versions";
