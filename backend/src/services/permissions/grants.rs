use std::collections::{HashMap, HashSet};

use laravel::cache;
use laravel::prelude::*;

use crate::models::{PermissionNode, Role, Subject, SubjectType, UserRole};

use super::context::PermissionContext;
use super::inheritance::{ReachedRole, earliest, reach_roles};
use super::resolver::{Grant, GrantSource};

// Role changes bump the epoch instead of finding every affected user: keys from older epochs
// are never read again and expire on their own...
const EPOCH_KEY: &str = "perm:epoch";

/// Every grant that applies to the user, cached until a change affects them. Expiry and context
/// are checked when resolving, so a cached grant still stops applying on time.
pub async fn of_user(user_id: i64) -> laravel::Result<Vec<Grant>> {
    let key = cache_key(user_id).await?;

    if let Some(cached) = cache::get::<Vec<Grant>>(&key).await? {
        return Ok(cached);
    }

    let grants = load(user_id).await?;
    cache::put(&key, &grants, 15.minutes()).await?;

    Ok(grants)
}

pub async fn forget_user(user_id: i64) -> laravel::Result<()> {
    cache::forget(&cache_key(user_id).await?).await?;

    Ok(())
}

pub async fn forget_all() -> laravel::Result<()> {
    cache::increment_or_add(EPOCH_KEY, 1, 365.days()).await?;

    Ok(())
}

async fn cache_key(user_id: i64) -> laravel::Result<String> {
    let epoch = match cache::get::<i64>(EPOCH_KEY).await? {
        Some(epoch) => epoch,
        None => cache::increment_or_add(EPOCH_KEY, 1, 365.days()).await?,
    };

    Ok(format!("perm:v{epoch}:user:{user_id}"))
}

async fn load(user_id: i64) -> laravel::Result<Vec<Grant>> {
    let mut grants: Vec<Grant> = PermissionNode::of(Subject::User(user_id))
        .await?
        .into_iter()
        .map(direct_grant)
        .collect();

    grants.extend(role_grants(user_id).await?);

    Ok(grants)
}

async fn role_grants(user_id: i64) -> laravel::Result<Vec<Grant>> {
    let roles: HashMap<i64, Role> = Role::query()
        .get()
        .await?
        .into_iter()
        .map(|role| (role.id, role))
        .collect();

    // Everyone holds the default role, globally and for good, without a membership row...
    let mut held: Vec<ReachedRole> = roles
        .values()
        .filter(|role| role.is_default())
        .map(|role| ReachedRole {
            role_id: role.id,
            context: PermissionContext::global(),
            expires_at: None,
        })
        .collect();
    held.extend(
        UserRole::query()
            .filter(UserRole::user_id.eq(user_id))
            .get()
            .await?
            .into_iter()
            .map(|membership| ReachedRole {
                role_id: membership.role_id,
                context: membership.context,
                expires_at: membership.expires_at,
            }),
    );
    let reached = reach_roles(held, &roles).await?;

    let role_ids: HashSet<i64> = reached.iter().map(|reach| reach.role_id).collect();
    let mut nodes_by_role: HashMap<i64, Vec<PermissionNode>> = HashMap::new();
    for node in PermissionNode::query()
        .filter(PermissionNode::subject_type.eq(SubjectType::Role) & PermissionNode::subject_id.is_in(role_ids))
        .get()
        .await?
    {
        nodes_by_role.entry(node.subject_id).or_default().push(node);
    }

    let mut grants = Vec::new();
    for reach in &reached {
        let (Some(role), Some(nodes)) = (roles.get(&reach.role_id), nodes_by_role.get(&reach.role_id)) else {
            continue;
        };

        grants.extend(nodes.iter().filter_map(|node| role_grant(reach, role, node)));
    }

    Ok(grants)
}

fn direct_grant(node: PermissionNode) -> Grant {
    Grant {
        pattern: node.node,
        allowed: node.allowed,
        source: GrantSource::DirectUser,
        context: node.context,
        expires_at: node.expires_at,
    }
}

/// The role's node as the user holds it: narrowed to the membership's context and ending with
/// whichever expires first. `None` when the two contexts conflict.
fn role_grant(reach: &ReachedRole, role: &Role, node: &PermissionNode) -> Option<Grant> {
    Some(Grant {
        pattern: node.node.clone(),
        allowed: node.allowed,
        source: GrantSource::Role {
            name: role.name.clone(),
            weight: role.weight,
        },
        context: reach.context.intersect(&node.context)?,
        expires_at: earliest(reach.expires_at, node.expires_at),
    })
}
