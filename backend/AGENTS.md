# Backend: spec and harness

The root `AGENTS.md` still applies. This file only covers the backend's spec and checks.

- `.spec/spec.md` says what to build (in Vietnamese), `.spec/adr.md` why, `.spec/tasks.md` in which order. SRS-V3 wins over all of them, and over the existing code.
- `.spec/rules.tsv` lists every `BR` and `QC` rule of the SRS with its ticket, status and tests. `tests/spec.rs` checks it as part of `cargo test`.
- `port/` holds the API contract for the web and mobile teams, a mock server for it, and the ports (trait plus fake) that let one flow be built before another exists. Read `port/README.md`.

## Working on a ticket

1. Read the ticket's section in `spec.md`, section 2 (rules for every API) and its rows in `rules.tsv`. Those are summaries: then read the full text of each rule and the permission table 3.2 in the SRS itself. It isn't in this repo; ask the team for "SRS-V3.docx", last edited 27/12/2026. The 24/12 export is outdated.
2. Build the API as `port/contract/` describes it. When that turns out wrong, change the contract in the same pull request and tell the web and mobile teams. When you need a flow that isn't finished, use its port; never query another flow's tables for something a port offers.
3. Write the tests with the code. For each rule, cover the allowed case, the refused case and, when the action is logged, a failing log.
4. Set the rule to `done` and name its tests: `tests/patients.rs::a_duplicate_id_is_refused`, separated by spaces. A fake may stand in only for a port owned by a later ticket; `tasks.md` says when that is enough to close.
5. Set the finished operations to `live` in the contract and connect your port, if the ticket owns one.
6. Run `./harness/verify.sh --ticket BE-10`. Use `--quick` while working; it doesn't run the API tests.
7. Mark the ticket `[~]` in `tasks.md`. Someone else reviews it before it becomes `[x]`.

## Rule statuses

| Status | Meaning |
|---|---|
| `todo` | Nothing yet, or only tables |
| `partial` | Some of it works through the API; the note says what is missing |
| `conflict` | The code does something the SRS forbids; the note says what |
| `done` | Works and has tests |
| `outside` | Not this backend's job; the note says whose |

Never mark a rule `done` to make the check pass, and never delete a rule: the check knows how many the SRS has. If the SRS changes, update the rows and the counts in `tests/spec.rs` together.
