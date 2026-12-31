-- +goose Up
-- create "absence_reviews" table
CREATE TABLE "absence_reviews" ("id" uuid NOT NULL, "direction" character varying NOT NULL, "reason" text NOT NULL, "contact_by" date NULL, "is_head_agreed" boolean NULL, "head_note" text NULL, "head_at" timestamptz NULL, "created_at" timestamptz NOT NULL, "episode_id" uuid NOT NULL, "created_by" bigint NOT NULL, "head_by" bigint NULL, PRIMARY KEY ("id"), CONSTRAINT "absence_reviews_accounts_creator" FOREIGN KEY ("created_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "absence_reviews_accounts_head" FOREIGN KEY ("head_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "absence_reviews_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "absencereview_episode_id" to table: "absence_reviews"
CREATE INDEX "absencereview_episode_id" ON "absence_reviews" ("episode_id");

-- +goose Down
-- reverse: create index "absencereview_episode_id" to table: "absence_reviews"
DROP INDEX "absencereview_episode_id";
-- reverse: create "absence_reviews" table
DROP TABLE "absence_reviews";
