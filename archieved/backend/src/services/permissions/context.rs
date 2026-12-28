use std::collections::BTreeMap;

use laravel::db;
use serde::{Deserialize, Serialize};

/// Key/value scope of a grant or a check, such as `{"clinic_id": "2"}`. An empty context is global.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, db::Json)]
#[serde(from = "BTreeMap<String, String>")]
pub struct PermissionContext(BTreeMap<String, String>);

impl PermissionContext {
    pub fn global() -> Self {
        Self::default()
    }

    #[must_use]
    pub fn with(self, key: &str, value: impl ToString) -> Self {
        let mut entries = self.0;
        entries.insert(key.to_owned(), value.to_string());

        Self::from(entries)
    }

    /// A grant scoped to this context applies to a check that carries every one of its entries.
    pub fn applies_to(&self, check: &Self) -> bool {
        self.0.iter().all(|(key, value)| check.0.get(key) == Some(value))
    }

    /// Both scopes at once, or `None` when they disagree on a key and so can never apply together.
    pub fn intersect(&self, other: &Self) -> Option<Self> {
        let mut entries = self.0.clone();

        for (key, value) in &other.0 {
            match entries.get(key) {
                Some(existing) if existing != value => return None,
                _ => entries.insert(key.clone(), value.clone()),
            };
        }

        Some(Self(entries))
    }

    pub fn specificity(&self) -> usize {
        self.0.len()
    }
}

impl From<BTreeMap<String, String>> for PermissionContext {
    fn from(entries: BTreeMap<String, String>) -> Self {
        let normalized = entries
            .into_iter()
            .map(|(key, value)| (key.trim().to_ascii_lowercase(), value.trim().to_owned()))
            .filter(|(key, value)| !key.is_empty() && !value.is_empty())
            .collect();

        Self(normalized)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn normalizes_keys_and_drops_blank_entries() {
        let context = PermissionContext::global().with(" Clinic_ID ", " 2 ").with("ward", " ");

        assert_eq!(context, PermissionContext::global().with("clinic_id", 2));
    }

    #[test]
    fn intersect_fails_on_conflicting_values() {
        let clinic_1 = PermissionContext::global().with("clinic_id", 1);
        let clinic_2 = PermissionContext::global().with("clinic_id", 2);
        let ward = PermissionContext::global().with("ward", "icu");

        assert_eq!(clinic_1.intersect(&clinic_2), None);
        assert_eq!(
            clinic_1.intersect(&ward),
            Some(PermissionContext::global().with("clinic_id", 1).with("ward", "icu"))
        );
    }
}
