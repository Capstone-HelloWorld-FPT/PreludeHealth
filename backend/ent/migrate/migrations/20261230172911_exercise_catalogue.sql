-- +goose Up
-- drop index "roadmapitem_roadmap_version_id_technique_id" from table: "roadmap_items"
DROP INDEX "roadmapitem_roadmap_version_id_technique_id";
-- modify "roadmap_items" table
ALTER TABLE "roadmap_items" ADD COLUMN "body_region" character varying NOT NULL DEFAULT '';
-- create index "roadmapitem_roadmap_version_id_technique_id_body_region" to table: "roadmap_items"
CREATE UNIQUE INDEX "roadmapitem_roadmap_version_id_technique_id_body_region" ON "roadmap_items" ("roadmap_version_id", "technique_id", "body_region");
-- modify "techniques" table
ALTER TABLE "techniques" ADD COLUMN "approved_rules_version" bigint NULL;
-- the rest of the guideline's table, out of use until the clinic approves each one
INSERT INTO "techniques" ("id", "code", "name", "skill", "is_active", "reference", "usual_time") VALUES
  (gen_random_uuid(), '33', 'Lăn trở khi nằm', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 33, trang 117', ''),
  (gen_random_uuid(), '38', 'Dáng đi', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 38, trang 135', ''),
  (gen_random_uuid(), '39', 'Đi với thanh song song', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 39, trang 139', ''),
  (gen_random_uuid(), '44', 'Thảm lăn', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 44, trang 153', ''),
  (gen_random_uuid(), '45', 'Lên xuống cầu thang', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 45, trang 156', ''),
  (gen_random_uuid(), '49', 'Vận động thụ động', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 49, trang 173', ''),
  (gen_random_uuid(), '50', 'Vận động có trợ giúp', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 50, trang 176', ''),
  (gen_random_uuid(), '51', 'Vận động chủ động', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 51, trang 179', ''),
  (gen_random_uuid(), '53', 'Vận động có kháng trở', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 53, trang 186', ''),
  (gen_random_uuid(), '54', 'Kéo dãn', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 54, trang 189', ''),
  (gen_random_uuid(), '67', 'Xe đạp tập', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 67, trang 237', ''),
  (gen_random_uuid(), '77', 'Ức chế co cứng chân', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 77, trang 272', ''),
  (gen_random_uuid(), '84', 'Điều hợp vận động', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 84, trang 294', ''),
  (gen_random_uuid(), '88', 'Ra vào xe lăn', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 88, trang 311', ''),
  (gen_random_uuid(), '89', 'Vận động thô bàn tay', 'occupational', false, 'Quyết định 3553/QĐ-BYT, quy trình 89, trang 314', ''),
  (gen_random_uuid(), '90', 'Vận động khéo léo bàn tay', 'occupational', false, 'Quyết định 3553/QĐ-BYT, quy trình 90, trang 317', ''),
  (gen_random_uuid(), '91', 'Phối hợp hai tay', 'occupational', false, 'Quyết định 3553/QĐ-BYT, quy trình 91, trang 320', ''),
  (gen_random_uuid(), '94', 'Sinh hoạt hằng ngày', 'occupational', false, 'Quyết định 3553/QĐ-BYT, quy trình 94, trang 329', ''),
  (gen_random_uuid(), '98', 'Nuốt', 'speech', false, 'Quyết định 3553/QĐ-BYT, quy trình 98, trang 344', ''),
  (gen_random_uuid(), '161', 'Bắt buộc sử dụng tay bên liệt', 'occupational', false, 'Quyết định 3553/QĐ-BYT, quy trình 161, trang 571', ''),
  (gen_random_uuid(), '162', 'Gương trị liệu', 'occupational', false, 'Quyết định 3553/QĐ-BYT, quy trình 162, trang 574', ''),
  (gen_random_uuid(), '202', 'Kích thích điện chức năng', 'physical', false, 'Quyết định 3553/QĐ-BYT, quy trình 202, trang 738', '')
ON CONFLICT ("code") DO NOTHING;

-- +goose Down
-- reverse: modify "techniques" table
ALTER TABLE "techniques" DROP COLUMN "approved_rules_version";
-- reverse: create index "roadmapitem_roadmap_version_id_technique_id_body_region" to table: "roadmap_items"
DROP INDEX "roadmapitem_roadmap_version_id_technique_id_body_region";
-- reverse: modify "roadmap_items" table
ALTER TABLE "roadmap_items" DROP COLUMN "body_region";
-- reverse: drop index "roadmapitem_roadmap_version_id_technique_id" from table: "roadmap_items"
CREATE UNIQUE INDEX "roadmapitem_roadmap_version_id_technique_id" ON "roadmap_items" ("roadmap_version_id", "technique_id");
