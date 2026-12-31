-- +goose Up
-- create "opening_hours" table
CREATE TABLE "opening_hours" ("id" uuid NOT NULL, "weekday" bigint NOT NULL, "half" character varying NOT NULL, "opens_at" character varying NOT NULL, "closes_at" character varying NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "opening_hours_time_rule" CHECK (((opens_at)::text < (closes_at)::text) AND ((((half)::text = 'morning'::text) AND ((closes_at)::text <= '12:00'::text)) OR (((half)::text = 'afternoon'::text) AND ((opens_at)::text >= '12:00'::text)))));
-- create index "openinghours_weekday_half" to table: "opening_hours"
CREATE UNIQUE INDEX "openinghours_weekday_half" ON "opening_hours" ("weekday", "half");
-- create "clinic_closures" table
CREATE TABLE "clinic_closures" ("id" uuid NOT NULL, "day" date NOT NULL, "half" character varying NOT NULL, "kind" character varying NOT NULL, "name" character varying NOT NULL, "created_at" timestamptz NOT NULL, "created_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "clinic_closures_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "clinicclosure_day_half" to table: "clinic_closures"
CREATE UNIQUE INDEX "clinicclosure_day_half" ON "clinic_closures" ("day", "half");

-- +goose Down
-- reverse: create index "clinicclosure_day_half" to table: "clinic_closures"
DROP INDEX "clinicclosure_day_half";
-- reverse: create "clinic_closures" table
DROP TABLE "clinic_closures";
-- reverse: create index "openinghours_weekday_half" to table: "opening_hours"
DROP INDEX "openinghours_weekday_half";
-- reverse: create "opening_hours" table
DROP TABLE "opening_hours";
