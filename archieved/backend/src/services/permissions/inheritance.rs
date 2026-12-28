use std::collections::{HashMap, HashSet, VecDeque};

use laravel::time::Timestamp;

use crate::models::{Role, RoleParent};

use super::context::PermissionContext;

/// A role an account holds, directly or through a chain of parents, with the chain's combined
/// context and earliest expiry.
pub struct ReachedRole {
    pub role_id: i64,
    pub context: PermissionContext,
    pub expires_at: Option<Timestamp>,
}

/// Walks up from each role the account holds to every ancestor role. A role reached along several
/// paths appears once per path, since each path may carry a different context or expiry.
pub async fn reach_roles(held: Vec<ReachedRole>, roles: &HashMap<i64, Role>) -> laravel::Result<Vec<ReachedRole>> {
    let parents = parents_by_role().await?;

    let mut queue: VecDeque<(ReachedRole, Vec<i64>)> = held
        .into_iter()
        .filter(|reach| roles.contains_key(&reach.role_id))
        .map(|reach| {
            let path = vec![reach.role_id];
            (reach, path)
        })
        .collect();
    let mut reached = Vec::new();

    while let Some((reach, path)) = queue.pop_front() {
        for link in parents.get(&reach.role_id).into_iter().flatten() {
            if path.contains(&link.parent_role_id) || !roles.contains_key(&link.parent_role_id) {
                continue;
            }
            let Some(context) = reach.context.intersect(&link.context) else {
                continue;
            };

            let mut parent_path = path.clone();
            parent_path.push(link.parent_role_id);
            let parent = ReachedRole {
                role_id: link.parent_role_id,
                context,
                expires_at: earliest(reach.expires_at, link.expires_at),
            };
            queue.push_back((parent, parent_path));
        }

        reached.push(reach);
    }

    Ok(reached)
}

/// Whether making `parent_role_id` a parent of `role_id` would let a role inherit from itself.
pub async fn would_create_cycle(role_id: i64, parent_role_id: i64) -> laravel::Result<bool> {
    let parents = parents_by_role().await?;
    let mut pending = vec![parent_role_id];
    let mut visited = HashSet::new();

    while let Some(current) = pending.pop() {
        if current == role_id {
            return Ok(true);
        }
        if visited.insert(current) {
            pending.extend(
                parents
                    .get(&current)
                    .into_iter()
                    .flatten()
                    .map(|link| link.parent_role_id),
            );
        }
    }

    Ok(false)
}

async fn parents_by_role() -> laravel::Result<HashMap<i64, Vec<RoleParent>>> {
    let mut parents: HashMap<i64, Vec<RoleParent>> = HashMap::new();
    for link in RoleParent::query().get().await? {
        parents.entry(link.role_id).or_default().push(link);
    }

    Ok(parents)
}

pub fn earliest(a: Option<Timestamp>, b: Option<Timestamp>) -> Option<Timestamp> {
    a.into_iter().chain(b).min()
}
