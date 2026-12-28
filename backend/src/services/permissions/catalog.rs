use serde::{Deserialize, Serialize};

use super::pattern::NodePattern;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Module {
    Accounts,
    Clinic,
    Roles,
    Patients,
    AuditLogs,
}

impl Module {
    pub const ALL: [Self; 5] = [
        Self::Accounts,
        Self::Clinic,
        Self::Roles,
        Self::Patients,
        Self::AuditLogs,
    ];

    pub const fn key(self) -> &'static str {
        match self {
            Self::Accounts => "accounts",
            Self::Clinic => "clinic",
            Self::Roles => "roles",
            Self::Patients => "patients",
            Self::AuditLogs => "audit_logs",
        }
    }

    pub const fn label(self) -> &'static str {
        match self {
            Self::Accounts => "Account management",
            Self::Clinic => "Clinic setup",
            Self::Roles => "Role management",
            Self::Patients => "Patient management",
            Self::AuditLogs => "Audit log",
        }
    }
}

#[derive(Debug, Serialize)]
pub struct PermissionDefinition {
    pub node: &'static str,
    pub module: Module,
    pub label: &'static str,
    pub description: &'static str,
    pub sensitive: bool,
}

// One entry per permission generates the enum, `Permission::ALL`, and each permission's definition,
// so the three can't drift apart...
macro_rules! permissions {
    ($(
        $variant:ident = $node:literal in $module:ident {
            label: $label:literal,
            description: $description:literal,
            sensitive: $sensitive:literal $(,)?
        }
    )*) => {
        #[derive(Clone, Copy, Debug, PartialEq, Eq, Hash, Serialize, Deserialize)]
        pub enum Permission {
            $(#[serde(rename = $node)] $variant,)*
        }

        impl Permission {
            pub const ALL: &[Self] = &[$(Self::$variant),*];

            pub const fn definition(self) -> &'static PermissionDefinition {
                match self {
                    $(Self::$variant => &PermissionDefinition {
                        node: $node,
                        module: Module::$module,
                        label: $label,
                        description: $description,
                        sensitive: $sensitive,
                    },)*
                }
            }
        }
    };
}

permissions! {
    AccountsView = "accounts.view" in Accounts {
        label: "View accounts",
        description: "See accounts' details and the roles they hold.",
        sensitive: false,
    }
    AccountsUpdate = "accounts.update" in Accounts {
        label: "Edit accounts",
        description: "Update accounts' profile details.",
        sensitive: false,
    }
    AccountsRolesManage = "accounts.roles.manage" in Accounts {
        label: "Assign roles to accounts",
        description: "Add or remove an account's roles.",
        sensitive: true,
    }
    AccountsPermissionsManage = "accounts.permissions.manage" in Accounts {
        label: "Manage account permissions",
        description: "Grant, deny or remove permissions directly on an account.",
        sensitive: true,
    }
    AccountsDepartmentHeadManage = "accounts.department_head.manage" in Accounts {
        label: "Choose the department head",
        description: "Choose the department head, who stands in for them and who approves for them.",
        sensitive: true,
    }
    ClinicSettingsManage = "clinic.settings.manage" in Clinic {
        label: "Change technical settings",
        description: "See every setting and change the technical ones. The department head decides the clinical ones.",
        sensitive: true,
    }
    RolesView = "roles.view" in Roles {
        label: "View roles",
        description: "See roles, what they inherit and the permissions each one grants.",
        sensitive: false,
    }
    RolesCreate = "roles.create" in Roles {
        label: "Create roles",
        description: "Create roles and set their priority (weight).",
        sensitive: true,
    }
    RolesUpdate = "roles.update" in Roles {
        label: "Edit roles",
        description: "Update a role's details, permissions and inheritance.",
        sensitive: true,
    }
    RolesDelete = "roles.delete" in Roles {
        label: "Delete roles",
        description: "Remove roles from the system.",
        sensitive: true,
    }
    PatientsView = "patients.view" in Patients {
        label: "View patients",
        description: "See patients' basic administrative details.",
        sensitive: false,
    }
    PatientsCreate = "patients.create" in Patients {
        label: "Register patients",
        description: "Admit patients and create their records.",
        sensitive: false,
    }
    PatientsUpdate = "patients.update" in Patients {
        label: "Update patient records",
        description: "Edit patients' administrative details.",
        sensitive: false,
    }
    PatientsRecordsView = "patients.records.view" in Patients {
        label: "View medical records",
        description: "See visit history, diagnoses and test results.",
        sensitive: true,
    }
    PatientsRecordsExport = "patients.records.export" in Patients {
        label: "Export medical records",
        description: "Download or export a patient's medical records.",
        sensitive: true,
    }
    AuditLogsView = "audit_logs.view" in AuditLogs {
        label: "View the audit log",
        description: "Follow the history of changes to roles and permissions.",
        sensitive: true,
    }
}

impl Permission {
    pub const fn node(self) -> &'static str {
        self.definition().node
    }

    /// What administering never opens: anything about patients.
    pub const fn is_about_patients(self) -> bool {
        matches!(self.definition().module, Module::Patients)
    }

    /// What administrators must never read, even with another role: medical records.
    pub const fn is_clinical(self) -> bool {
        matches!(self, Self::PatientsRecordsView | Self::PatientsRecordsExport)
    }
}

#[derive(Debug, Serialize)]
pub struct Catalog {
    pub super_wildcard: NodePattern,
    pub modules: Vec<ModuleCatalog>,
}

#[derive(Debug, Serialize)]
pub struct ModuleCatalog {
    pub key: Module,
    pub label: &'static str,
    pub wildcard: NodePattern,
    pub permissions: Vec<&'static PermissionDefinition>,
}

pub fn catalog() -> Catalog {
    let modules = Module::ALL
        .into_iter()
        .map(|module| ModuleCatalog {
            key: module,
            label: module.label(),
            wildcard: NodePattern::module(module),
            permissions: Permission::ALL
                .iter()
                .map(|permission| permission.definition())
                .filter(|definition| definition.module == module)
                .collect(),
        })
        .collect();

    Catalog {
        super_wildcard: NodePattern::everything(),
        modules,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn every_node_lives_under_its_module() {
        for permission in Permission::ALL {
            let definition = permission.definition();
            let prefix = format!("{}.", definition.module.key());

            assert!(
                definition.node.starts_with(&prefix),
                "{} is not under {prefix}",
                definition.node
            );
        }
    }

    #[test]
    fn serializes_as_its_node() {
        for &permission in Permission::ALL {
            assert_eq!(serde_json::to_value(permission).unwrap(), permission.node());
        }
    }
}
