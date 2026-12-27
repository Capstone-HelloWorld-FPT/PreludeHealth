//! Keeps `.spec/rules.tsv` honest: every `BR` and `QC` rule of the SRS is listed, belongs to a real ticket, and counts as
//! done only with a test that exists. It can't tell whether that test proves the rule; reviewers do.

use std::collections::{BTreeMap, BTreeSet};
use std::path::Path;
use std::{env, fs};

const HEADER: &str = "id\ttitle\tticket\tstatus\ttests\tnote";

/// How many rules each series has, so a deleted row is noticed: SRS-V3 of 27/12/2026, the version with QC-47.
const RULES_PER_SERIES: [(&str, usize); 18] = [
    ("BR-60", 34),
    ("BR-61", 12),
    ("BR-62", 16),
    ("BR-63", 19),
    ("BR-64", 16),
    ("BR-65", 10),
    ("BR-66", 20),
    ("BR-67", 19),
    ("BR-68", 18),
    ("BR-69", 11),
    ("BR-70", 14),
    ("BR-77", 10),
    ("BR-78", 16),
    ("BR-104", 14),
    ("BR-105", 17),
    ("BR-106", 17),
    ("BR-107", 15),
    ("QC", 47),
];

struct Rule<'a> {
    id: &'a str,
    ticket: &'a str,
    status: &'a str,
    tests: Vec<&'a str>,
    note: &'a str,
}

fn parse_rules(text: &str) -> Result<Vec<Rule<'_>>, String> {
    let mut lines = text.lines();
    if lines.next() != Some(HEADER) {
        return Err(format!("the first line must be {HEADER:?}"));
    }

    lines
        .map(|line| {
            let [id, title, ticket, status, tests, note] = line.split('\t').collect::<Vec<_>>()[..] else {
                return Err(format!("expected 6 tab-separated columns: {line}"));
            };
            if title.is_empty() {
                return Err(format!("{id}: no title"));
            }

            Ok(Rule {
                id,
                ticket,
                status,
                tests: tests.split_whitespace().collect(),
                note,
            })
        })
        .collect()
}

/// Each ticket's mark, from the lines that look like ``- [x] `BE-01`: title``.
fn parse_tickets(text: &str) -> BTreeMap<&str, char> {
    text.lines()
        .filter_map(|line| {
            let (mark, rest) = line.strip_prefix("- [")?.split_once("] `")?;
            let (id, _) = rest.split_once('`')?;

            Some((id, mark.chars().next()?))
        })
        .collect()
}

/// Whether `source` holds an active test function called `name`.
fn has_test(source: &str, name: &str) -> bool {
    let lines: Vec<&str> = source.lines().map(str::trim).collect();
    let signature = format!("fn {name}(");

    lines.iter().enumerate().any(|(index, line)| {
        let starts_here = line.strip_prefix("async ").unwrap_or(line).starts_with(&signature);
        let attributes: Vec<&&str> = lines[..index]
            .iter()
            .rev()
            .take_while(|line| line.starts_with("#[") || line.starts_with("///"))
            .collect();

        starts_here
            && attributes
                .iter()
                .any(|line| line.starts_with("#[test") || line.starts_with("#[laravel::test"))
            && !attributes.iter().any(|line| line.starts_with("#[ignore"))
    })
}

/// Looks up a reference such as `tests/accounts.rs::an_account_needs_an_email_or_a_phone`.
fn test_exists(reference: &str) -> bool {
    reference.split_once("::").is_some_and(|(file, name)| {
        let path = Path::new(env!("CARGO_MANIFEST_DIR")).join(file);

        fs::read_to_string(path).is_ok_and(|source| has_test(&source, name))
    })
}

fn row_problem(rule: &Rule, tickets: &BTreeMap<&str, char>, exists: impl Fn(&str) -> bool) -> Option<String> {
    let id = rule.id;

    if let Some(missing) = rule.tests.iter().find(|test| !exists(test)) {
        return Some(format!("{id}: no active test {missing}"));
    }
    if rule.status == "outside" {
        return (rule.ticket != "-" || rule.note.is_empty())
            .then(|| format!("{id}: `outside` needs ticket `-` and a note saying who covers it"));
    }
    if !tickets.contains_key(rule.ticket) {
        return Some(format!("{id}: ticket {} is not in tasks.md", rule.ticket));
    }

    match rule.status {
        "todo" => None,
        "partial" | "conflict" => rule
            .note
            .is_empty()
            .then(|| format!("{id}: `{}` needs a note", rule.status)),
        "done" => rule.tests.is_empty().then(|| format!("{id}: `done` needs a test")),
        other => Some(format!("{id}: unknown status {other:?}")),
    }
}

fn numbering_problems(rules: &[Rule]) -> Vec<String> {
    let mut seen = BTreeSet::new();
    let mut problems: Vec<String> = rules
        .iter()
        .filter(|rule| !seen.insert(rule.id.to_owned()))
        .map(|rule| format!("{}: listed twice", rule.id))
        .collect();
    let expected: BTreeSet<String> = RULES_PER_SERIES
        .iter()
        .flat_map(|(series, count)| (1..=*count).map(move |number| format!("{series}-{number:02}")))
        .collect();

    problems.extend(expected.difference(&seen).map(|id| format!("{id}: missing")));
    problems.extend(seen.difference(&expected).map(|id| format!("{id}: not in the SRS")));
    problems
}

fn unfinished<'a>(rules: &'a [Rule], ticket: &str) -> Vec<&'a str> {
    rules
        .iter()
        .filter(|rule| rule.ticket == ticket && rule.status != "done")
        .map(|rule| rule.id)
        .collect()
}

fn read_spec(file: &str) -> String {
    let path = Path::new(env!("CARGO_MANIFEST_DIR")).join(".spec").join(file);

    fs::read_to_string(&path).unwrap_or_default()
}

#[test]
fn every_srs_rule_is_tracked() {
    let (rules_file, tasks_file) = (read_spec("rules.tsv"), read_spec("tasks.md"));
    let rules = parse_rules(&rules_file).unwrap();
    let tickets = parse_tickets(&tasks_file);

    let mut problems = numbering_problems(&rules);
    problems.extend(rules.iter().filter_map(|rule| row_problem(rule, &tickets, test_exists)));
    for (ticket, _) in tickets.iter().filter(|(_, mark)| **mark == 'x') {
        let open = unfinished(&rules, ticket);
        if !open.is_empty() {
            problems.push(format!("{ticket} is closed but these rules aren't done: {open:?}"));
        }
    }

    assert!(problems.is_empty(), "\n{}", problems.join("\n"));
}

/// `harness/verify.sh --ticket BE-07` sets `SPEC_TICKET` to check that the ticket can be closed.
#[test]
fn the_requested_ticket_is_finished() {
    let Ok(ticket) = env::var("SPEC_TICKET") else {
        return;
    };
    let (rules_file, tasks_file) = (read_spec("rules.tsv"), read_spec("tasks.md"));
    let rules = parse_rules(&rules_file).unwrap();

    assert!(
        parse_tickets(&tasks_file).contains_key(ticket.as_str()),
        "{ticket} is not in tasks.md"
    );
    assert_eq!(
        unfinished(&rules, &ticket),
        Vec::<&str>::new(),
        "{ticket} has open rules"
    );
}

#[test]
fn a_done_rule_needs_an_existing_test() {
    let tickets = parse_tickets("- [ ] `BE-01`: One\n- [x] `BE-02`: Two");
    assert_eq!(tickets, BTreeMap::from([("BE-01", ' '), ("BE-02", 'x')]));

    let problem = |row: &str| {
        let text = format!("{HEADER}\n{row}");
        let rules = parse_rules(&text).unwrap();
        row_problem(&rules[0], &tickets, |test| test == "tests/a.rs::works")
    };

    assert_eq!(problem("QC-01\tA\tBE-01\tdone\ttests/a.rs::works\t"), None);
    assert_eq!(problem("QC-01\tA\tBE-01\ttodo\t\t"), None);
    assert_eq!(problem("QC-01\tA\t-\toutside\t\tThe app"), None);

    for bad in [
        "QC-01\tA\tBE-01\tdone\t\t",
        "QC-01\tA\tBE-01\tdone\ttests/a.rs::gone\t",
        "QC-01\tA\tBE-09\ttodo\t\t",
        "QC-01\tA\tBE-01\tconflict\t\t",
        "QC-01\tA\t-\toutside\t\t",
        "QC-01\tA\tBE-01\tfinished\t\t",
    ] {
        assert!(problem(bad).is_some(), "accepted {bad:?}");
    }
}

#[test]
fn only_active_tests_count() {
    let source = "#[laravel::test]\nasync fn works(app: Application) {}\n\
                  #[test]\n#[ignore]\nfn skipped() {}\n\
                  fn helper() {}\n\
                  // fn commented() {}";

    assert!(has_test(source, "works"));
    for name in ["skipped", "helper", "commented", "work"] {
        assert!(!has_test(source, name), "{name} is not an active test");
    }
}
