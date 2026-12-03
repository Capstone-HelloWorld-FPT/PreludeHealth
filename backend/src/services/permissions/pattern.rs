use std::fmt;
use std::future;

use laravel::Newtype;
use laravel::validation::{Field, RuleError, ValidationRule};
use serde::{Deserialize, Serialize};

use super::catalog::{Module, Permission};

/// A stored permission node: an exact node (`patients.view`), a prefix wildcard
/// (`patients.*`, `patients.records.*`), or `*` for everything.
#[derive(Clone, Debug, PartialEq, Eq, Hash, Serialize, Deserialize, Newtype)]
#[serde(from = "String")]
pub struct NodePattern(String);

/// How closely a pattern names a permission. Exact beats any wildcard, and a deeper wildcard
/// (`patients.records.*`) beats a shallower one (`patients.*`, then `*`).
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
pub enum Coverage {
    Wildcard { depth: usize },
    Exact,
}

impl NodePattern {
    pub fn new(raw: &str) -> Self {
        Self(raw.trim().to_ascii_lowercase())
    }

    pub fn everything() -> Self {
        Self("*".to_owned())
    }

    pub fn module(module: Module) -> Self {
        Self(format!("{}.*", module.key()))
    }

    pub fn as_str(&self) -> &str {
        &self.0
    }

    pub fn coverage(&self, permission: Permission) -> Option<Coverage> {
        let node = permission.node();
        if self.0 == node {
            return Some(Coverage::Exact);
        }

        let prefix = self.0.strip_suffix('*')?;
        let covers = prefix.is_empty() || (prefix.ends_with('.') && node.starts_with(prefix));

        covers.then(|| Coverage::Wildcard {
            depth: prefix.matches('.').count(),
        })
    }

    /// Whether the pattern covers at least one permission in the catalog.
    pub fn is_known(&self) -> bool {
        Permission::ALL
            .iter()
            .any(|&permission| self.coverage(permission).is_some())
    }
}

impl From<String> for NodePattern {
    fn from(raw: String) -> Self {
        Self::new(&raw)
    }
}

impl From<&str> for NodePattern {
    fn from(raw: &str) -> Self {
        Self::new(raw)
    }
}

impl From<Permission> for NodePattern {
    fn from(permission: Permission) -> Self {
        Self(permission.node().to_owned())
    }
}

impl fmt::Display for NodePattern {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.0)
    }
}

pub struct KnownNode;

impl ValidationRule for KnownNode {
    fn validate(&self, field: &Field<'_>) -> impl Future<Output = Result<(), RuleError>> + Send {
        let result = match field.value.and_then(|value| value.as_str()) {
            Some(raw) if NodePattern::new(raw).is_known() => Ok(()),
            _ => Err(field.reject("Unknown permission node.")),
        };

        future::ready(result)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ranks_exact_above_deeper_wildcards() {
        let target = Permission::PatientsRecordsExport;

        let everything = NodePattern::everything().coverage(target);
        let module = NodePattern::new("patients.*").coverage(target);
        let records = NodePattern::new("patients.records.*").coverage(target);
        let exact = NodePattern::from(target).coverage(target);

        assert!(everything < module && module < records && records < exact);
    }

    #[test]
    fn wildcards_only_match_whole_segments() {
        assert_eq!(NodePattern::new("patients.*").coverage(Permission::RolesView), None);
        assert_eq!(NodePattern::new("patient*").coverage(Permission::PatientsView), None);
        assert_eq!(NodePattern::new("patients").coverage(Permission::PatientsView), None);
    }

    #[test]
    fn known_patterns_cover_some_catalog_permission() {
        assert!(NodePattern::new(" Patients.Records.* ").is_known());
        assert!(NodePattern::everything().is_known());
        assert!(!NodePattern::new("patients.records").is_known());
        assert!(!NodePattern::new("nonexistent.permission").is_known());
    }
}
