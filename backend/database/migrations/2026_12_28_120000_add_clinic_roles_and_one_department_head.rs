use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    // A role somebody already made under one of these names keeps its permissions...
    tx.query(
        "WITH added AS ( \
           INSERT INTO roles (name, display_name, weight, created_at, updated_at) VALUES \
             ('patient', 'Người bệnh', 10, now(), now()), \
             ('caregiver', 'Người nhà', 10, now(), now()), \
             ('receptionist', 'Lễ tân', 50, now(), now()), \
             ('doctor', 'Bác sĩ', 50, now(), now()), \
             ('therapist', 'Kỹ thuật viên', 50, now(), now()), \
             ('curator', 'Curator', 50, now(), now()), \
             ('admin', 'Quản trị', 100, now(), now()) \
           ON CONFLICT (name) DO NOTHING RETURNING id, name) \
         INSERT INTO permission_nodes (subject_type, subject_id, node, allowed, created_at, updated_at) \
         SELECT 'role', added.id, granted.node, true, now(), now() FROM added \
         JOIN (VALUES \
             ('receptionist', 'patients.view'), ('receptionist', 'patients.create'), ('receptionist', 'patients.update'), \
             ('doctor', 'patients.view'), ('doctor', 'patients.records.view'), \
             ('therapist', 'patients.view'), ('therapist', 'patients.records.view'), \
             ('admin', 'accounts.*'), ('admin', 'roles.*'), ('admin', 'audit_logs.*') \
         ) AS granted (role, node) ON granted.role = added.name",
    )
    .statement()
    .await?;

    tx.query("CREATE UNIQUE INDEX doctors_one_department_head ON doctors (is_department_head) WHERE is_department_head")
        .statement()
        .await?;

    // Sessions had no area until now, so the column's default would take permissions from staff who are signed in...
    tx.query("UPDATE refresh_tokens SET area = 'work'").statement().await?;

    Ok(())
}
