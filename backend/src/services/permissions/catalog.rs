use serde::{Deserialize, Serialize};

use super::pattern::NodePattern;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Module {
    Accounts,
    Roles,
    Patients,
    Appointments,
    DataBreaches,
    Guidelines,
    AuditLogs,
}

impl Module {
    pub const ALL: [Self; 7] = [
        Self::Accounts,
        Self::Roles,
        Self::Patients,
        Self::Appointments,
        Self::DataBreaches,
        Self::Guidelines,
        Self::AuditLogs,
    ];

    pub const fn key(self) -> &'static str {
        match self {
            Self::Accounts => "accounts",
            Self::Roles => "roles",
            Self::Patients => "patients",
            Self::Appointments => "appointments",
            Self::DataBreaches => "data_breaches",
            Self::Guidelines => "guidelines",
            Self::AuditLogs => "audit_logs",
        }
    }

    pub const fn label(self) -> &'static str {
        match self {
            Self::Accounts => "Account management",
            Self::Roles => "Role management",
            Self::Patients => "Patient management",
            Self::Appointments => "Appointments and staff assignment",
            Self::DataBreaches => "Data breaches",
            Self::Guidelines => "Guideline library",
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
    AppointmentsManage = "appointments.manage" in Appointments {
        label: "Manage appointments",
        description: "Book, change and cancel visits and sessions, and phone patients.",
        sensitive: false,
    }
    AppointmentsStaffAssign = "appointments.staff.assign" in Appointments {
        label: "Assign staff to patients",
        description: "Ask for another main doctor, and assign or change therapists.",
        sensitive: false,
    }
    PatientsRoadmapsView = "patients.roadmaps.view" in Patients {
        label: "View treatment roadmaps",
        description: "See the roadmap, therapy orders and handover notes of the patients they treat.",
        sensitive: true,
    }
    PatientsRoadmapsApprove = "patients.roadmaps.approve" in Patients {
        label: "Approve treatment roadmaps",
        description: "Approve, reject and pause their patients' roadmaps, and confirm the stage and consent behind them.",
        sensitive: true,
    }
    PatientsTherapyOrdersManage = "patients.therapy_orders.manage" in Patients {
        label: "Order therapy",
        description: "Order therapy for their patients, and cancel it.",
        sensitive: true,
    }
    PatientsProposalsSend = "patients.proposals.send" in Patients {
        label: "Propose changes to a roadmap",
        description: "Send the main doctor a proposal about a patient they treat.",
        sensitive: false,
    }
    PatientsProposalsDecide = "patients.proposals.decide" in Patients {
        label: "Decide proposals",
        description: "Accept or turn down what therapists propose about their patients.",
        sensitive: true,
    }
    PatientsVisitsManage = "patients.visits.manage" in Patients {
        label: "Manage their patients' visits",
        description: "See, book, change and cancel visits of the patients they treat.",
        sensitive: false,
    }
    PatientsHandoversWrite = "patients.handovers.write" in Patients {
        label: "Write handover notes",
        description: "Write the note for whoever takes over a patient they treat.",
        sensitive: false,
    }
    PatientsTreatmentConsentsRecord = "patients.treatment_consents.record" in Patients {
        label: "Record treatment consents",
        description: "Record at the desk what a patient decided about a treatment roadmap.",
        sensitive: false,
    }
    DataBreachesReport = "data_breaches.report" in DataBreaches {
        label: "Report data breaches",
        description: "Report a leak of personal data.",
        sensitive: false,
    }
    DataBreachesManage = "data_breaches.manage" in DataBreaches {
        label: "Follow up data breaches",
        description: "See reported leaks and record what was done about them.",
        sensitive: true,
    }
    GuidelinesView = "guidelines.view" in Guidelines {
        label: "View guidelines",
        description: "Sign in to Prelude Studio and see guidelines, including unpublished drafts.",
        sensitive: false,
    }
    GuidelinesImport = "guidelines.import" in Guidelines {
        label: "Import guidelines",
        description: "Add guidelines, upload their PDFs and extracted text, and discard drafts.",
        sensitive: false,
    }
    GuidelinesEdit = "guidelines.edit" in Guidelines {
        label: "Edit guidelines",
        description: "Correct extracted text and guidelines' details.",
        sensitive: false,
    }
    GuidelinesReview = "guidelines.review" in Guidelines {
        label: "Review guidelines",
        description: "Approve extracted content as faithful to the source.",
        sensitive: false,
    }
    GuidelinesPublish = "guidelines.publish" in Guidelines {
        label: "Publish guidelines",
        description: "Make an approved revision searchable, or go back to an earlier one.",
        sensitive: true,
    }
    GuidelinesArchive = "guidelines.archive" in Guidelines {
        label: "Archive guidelines",
        description: "Withdraw a published guideline from search.",
        sensitive: true,
    }
    GuidelinesAsk = "guidelines.ask" in Guidelines {
        label: "Ask the guidelines",
        description: "Search published guidelines and get answers that cite them.",
        sensitive: false,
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
