use laravel::db::AnyTransaction;

// A role somebody deleted is skipped, and a permission somebody already set on a role, even to deny it, stays...
pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.query(
        "INSERT INTO permission_nodes (subject_type, subject_id, node, allowed, created_at, updated_at) \
         SELECT 'role', roles.id, granted.node, true, now(), now() FROM roles \
         JOIN (VALUES \
             ('receptionist', 'appointments.manage'), ('receptionist', 'appointments.staff.assign'), \
             ('receptionist', 'patients.treatment_consents.record'), ('receptionist', 'data_breaches.report'), \
             ('doctor', 'patients.roadmaps.view'), ('doctor', 'patients.roadmaps.approve'), \
             ('doctor', 'patients.therapy_orders.manage'), ('doctor', 'patients.proposals.decide'), \
             ('doctor', 'patients.visits.manage'), ('doctor', 'patients.handovers.write'), \
             ('doctor', 'data_breaches.report'), \
             ('therapist', 'patients.roadmaps.view'), ('therapist', 'patients.proposals.send'), \
             ('therapist', 'patients.handovers.write'), ('therapist', 'data_breaches.report'), \
             ('curator', 'data_breaches.report'), \
             ('admin', 'data_breaches.*') \
         ) AS granted (role, node) ON granted.role = roles.name \
         ON CONFLICT DO NOTHING",
    )
    .statement()
    .await?;

    Ok(())
}
