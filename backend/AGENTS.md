# Backend: spec and harness

The root `AGENTS.md` still applies. This file only covers the backend's spec and checks.

- `.spec/spec.md` says what to build (in Vietnamese), `.spec/adr.md` why, `.spec/tasks.md` in which order. SRS-V3 wins over all of them, and over the existing code.
- `.spec/rules.tsv` lists every `BR` and `QC` rule of the SRS with its ticket, status and tests. `tests/spec.rs` checks it as part of `cargo test`.

## Working on a ticket

1. Read the ticket's section in `spec.md`, section 2 (rules for every API) and its rows in `rules.tsv`. Those are summaries: then read the full text of each rule and the permission table 3.2 in the SRS itself. It isn't in this repo; ask the team for "SRS-V3.docx", last edited 27/12/2026. The 24/12 export is outdated.
2. Write the tests with the code. For each rule, cover the allowed case, the refused case and, when the action is logged, a failing log.
3. Set the rule to `done` and name its tests: `tests/patients.rs::a_duplicate_id_is_refused`, separated by spaces.
4. Run `./harness/verify.sh --ticket BE-10`. Use `--quick` while working; it doesn't run the API tests.
5. Mark the ticket `[~]` in `tasks.md`. Someone else reviews it before it becomes `[x]`.

## Rule statuses

| Status | Meaning |
|---|---|
| `todo` | Nothing yet, or only tables |
| `partial` | Some of it works through the API; the note says what is missing |
| `conflict` | The code does something the SRS forbids; the note says what |
| `done` | Works and has tests |
| `outside` | Not this backend's job; the note says whose |

Never mark a rule `done` to make the check pass, and never delete a rule: the check knows how many the SRS has. If the SRS changes, update the rows and the counts in `tests/spec.rs` together.
