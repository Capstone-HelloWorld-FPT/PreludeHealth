use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use super::catalog::Permission;
use super::context::PermissionContext;
use super::pattern::{Coverage, NodePattern};

/// A permission node that applies to an account, either set on them directly or reached through a role.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Grant {
    pub pattern: NodePattern,
    pub allowed: bool,
    pub source: GrantSource,
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
}

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(tag = "type", rename_all = "snake_case")]
pub enum GrantSource {
    /// Listed in `SUPER_ADMINS`. Never stored as a grant: it only explains a decision.
    SuperAdmin,
    DirectAccount,
    Role {
        name: String,
        weight: i32,
    },
}

/// The outcome of a check. Without a winning grant, the permission is denied by default.
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct Decision {
    #[serde(rename = "node")]
    pub permission: Permission,
    pub allowed: bool,
    pub matched_pattern: Option<NodePattern>,
    pub source: Option<GrantSource>,
    pub expires_at: Option<Timestamp>,
}

/// Ranks the grants that cover a permission. Fields compare in order, so the first difference
/// decides: direct grants beat roles, then heavier roles, narrower contexts, closer patterns,
/// and finally a deny beats an allow.
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
struct Precedence {
    is_direct: bool,
    role_weight: i32,
    context_specificity: usize,
    coverage: Coverage,
    is_deny: bool,
}

pub fn resolve(grants: &[Grant], permission: Permission, check: &PermissionContext, now: Timestamp) -> Decision {
    let winner = grants
        .iter()
        .filter(|grant| grant.is_active(now) && grant.context.applies_to(check))
        .filter_map(|grant| Some((grant.precedence(permission)?, grant)))
        .max_by_key(|&(precedence, _)| precedence)
        .map(|(_, grant)| grant);

    Decision {
        permission,
        allowed: winner.is_some_and(|grant| grant.allowed),
        matched_pattern: winner.map(|grant| grant.pattern.clone()),
        source: winner.map(|grant| grant.source.clone()),
        expires_at: winner.and_then(|grant| grant.expires_at),
    }
}

impl Decision {
    pub fn super_admin(permission: Permission) -> Self {
        Self {
            permission,
            allowed: true,
            matched_pattern: Some(NodePattern::everything()),
            source: Some(GrantSource::SuperAdmin),
            expires_at: None,
        }
    }
}

impl Grant {
    fn is_active(&self, now: Timestamp) -> bool {
        self.expires_at.is_none_or(|expires_at| expires_at > now)
    }

    fn precedence(&self, permission: Permission) -> Option<Precedence> {
        let coverage = self.pattern.coverage(permission)?;
        let (is_direct, role_weight) = match self.source {
            GrantSource::SuperAdmin => (true, i32::MAX),
            GrantSource::DirectAccount => (true, 0),
            GrantSource::Role { weight, .. } => (false, weight),
        };

        Some(Precedence {
            is_direct,
            role_weight,
            context_specificity: self.context.specificity(),
            coverage,
            is_deny: !self.allowed,
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn ts(secs: i64) -> Timestamp {
        Timestamp::from_second(secs).unwrap()
    }

    fn global(grants: &[Grant], permission: Permission) -> Decision {
        resolve(grants, permission, &PermissionContext::global(), ts(100))
    }

    fn role_grant(pattern: &str, allowed: bool, role: &str, weight: i32) -> Grant {
        Grant {
            pattern: NodePattern::new(pattern),
            allowed,
            source: GrantSource::Role {
                name: role.to_owned(),
                weight,
            },
            context: PermissionContext::global(),
            expires_at: None,
        }
    }

    fn direct_grant(pattern: &str, allowed: bool) -> Grant {
        Grant {
            pattern: NodePattern::new(pattern),
            allowed,
            source: GrantSource::DirectAccount,
            context: PermissionContext::global(),
            expires_at: None,
        }
    }

    fn role_source(name: &str, weight: i32) -> GrantSource {
        GrantSource::Role {
            name: name.to_owned(),
            weight,
        }
    }

    #[test]
    fn defaults_to_deny_when_no_grant_matches() {
        let decision = global(&[], Permission::PatientsView);

        assert!(!decision.allowed);
        assert_eq!(decision.source, None);
    }

    #[test]
    fn direct_account_deny_overrides_role_allow() {
        let grants = [
            role_grant("patients.*", true, "doctor", 50),
            direct_grant("patients.records.export", false),
        ];

        let export = global(&grants, Permission::PatientsRecordsExport);
        let view = global(&grants, Permission::PatientsView);

        assert!(!export.allowed);
        assert_eq!(export.source, Some(GrantSource::DirectAccount));
        assert!(view.allowed);
        assert_eq!(view.source, Some(role_source("doctor", 50)));
    }

    #[test]
    fn heavier_role_overrides_lighter_role() {
        let grants = [
            role_grant("patients.records.export", false, "nurse", 10),
            role_grant("patients.records.export", true, "doctor", 50),
        ];

        let decision = global(&grants, Permission::PatientsRecordsExport);

        assert!(decision.allowed);
        assert_eq!(decision.source, Some(role_source("doctor", 50)));
    }

    #[test]
    fn closer_patterns_beat_broader_wildcards() {
        let grants = [
            role_grant("*", true, "admin", 100),
            role_grant("patients.*", false, "admin", 100),
            role_grant("patients.view", true, "admin", 100),
        ];

        assert!(global(&grants, Permission::PatientsView).allowed);
        assert!(!global(&grants, Permission::PatientsUpdate).allowed);
        assert!(global(&grants, Permission::RolesView).allowed);
    }

    #[test]
    fn narrower_context_beats_global_and_mismatched_context_is_ignored() {
        let mut clinic_2_deny = role_grant("patients.view", false, "doctor", 50);
        clinic_2_deny.context = PermissionContext::global().with("clinic_id", 2);
        let grants = [role_grant("patients.view", true, "doctor", 50), clinic_2_deny];

        let in_clinic = |id: i64| {
            let check = PermissionContext::global().with("clinic_id", id);
            resolve(&grants, Permission::PatientsView, &check, ts(100))
        };

        assert!(in_clinic(1).allowed);
        assert!(!in_clinic(2).allowed);
    }

    #[test]
    fn expired_grants_are_ignored() {
        let mut temporary = direct_grant("patients.view", true);
        temporary.expires_at = Some(ts(100));
        let grants = [temporary];

        let before = resolve(&grants, Permission::PatientsView, &PermissionContext::global(), ts(99));
        let after = resolve(&grants, Permission::PatientsView, &PermissionContext::global(), ts(100));

        assert!(before.allowed);
        assert!(!after.allowed);
    }

    #[test]
    fn deny_wins_an_exact_tie() {
        let grants = [
            role_grant("patients.view", true, "role_a", 20),
            role_grant("patients.view", false, "role_b", 20),
        ];

        assert!(!global(&grants, Permission::PatientsView).allowed);
    }
}
