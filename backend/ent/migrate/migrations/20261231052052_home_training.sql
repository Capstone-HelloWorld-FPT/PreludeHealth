-- +goose Up
-- modify "patients" table
ALTER TABLE "patients" ADD COLUMN "training_address" text NULL;
-- modify "exercise_results" table
ALTER TABLE "exercise_results" ADD COLUMN "done_at" timestamptz NULL;
-- modify "treatment_episodes" table
ALTER TABLE "treatment_episodes" ADD COLUMN "skip_streak_told_on" date NULL, ADD COLUMN "skip_rate_told_on" date NULL;
-- create "exercise_videos" table
CREATE TABLE "exercise_videos" ("id" uuid NOT NULL, "content_type" character varying NOT NULL, "size_bytes" bigint NOT NULL, "seconds" bigint NOT NULL, "created_at" timestamptz NOT NULL, "exercise_result_id" uuid NOT NULL, "episode_id" uuid NOT NULL, "uploaded_by" bigint NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "exercise_videos_accounts_uploader" FOREIGN KEY ("uploaded_by") REFERENCES "accounts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "exercise_videos_exercise_results_exercise_result" FOREIGN KEY ("exercise_result_id") REFERENCES "exercise_results" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, CONSTRAINT "exercise_videos_treatment_episodes_episode" FOREIGN KEY ("episode_id") REFERENCES "treatment_episodes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION);
-- create index "exercisevideo_episode_id" to table: "exercise_videos"
CREATE INDEX "exercisevideo_episode_id" ON "exercise_videos" ("episode_id");
-- create index "exercisevideo_exercise_result_id" to table: "exercise_videos"
CREATE UNIQUE INDEX "exercisevideo_exercise_result_id" ON "exercise_videos" ("exercise_result_id");

-- +goose Down
-- reverse: create index "exercisevideo_exercise_result_id" to table: "exercise_videos"
DROP INDEX "exercisevideo_exercise_result_id";
-- reverse: create index "exercisevideo_episode_id" to table: "exercise_videos"
DROP INDEX "exercisevideo_episode_id";
-- reverse: create "exercise_videos" table
DROP TABLE "exercise_videos";
-- reverse: modify "treatment_episodes" table
ALTER TABLE "treatment_episodes" DROP COLUMN "skip_rate_told_on", DROP COLUMN "skip_streak_told_on";
-- reverse: modify "exercise_results" table
ALTER TABLE "exercise_results" DROP COLUMN "done_at";
-- reverse: modify "patients" table
ALTER TABLE "patients" DROP COLUMN "training_address";
