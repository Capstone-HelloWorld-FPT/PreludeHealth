use laravel::auth::Authenticate;
use laravel::http::middleware::{LimitBody, LimitUploads, Throttle, Timeout};
use laravel::prelude::*;

use super::{
    alerts, assistant, caregivers, clinic, clinic_sessions, closures, compliance, examinations, files, home_exercises,
    main_doctors, notifications, outages, patients, proposals, roadmaps, schedule, therapy_orders,
};
use crate::http::guards::JwtGuard;
use crate::http::handlers::{
    account_permissions, account_roles, accounts, audit_logs, auth, avatar_uploads, chat_messages, email_verification,
    google_auth, guideline_approvals, guideline_blank_pages, guideline_blocks, guideline_change_requests,
    guideline_files, guideline_outlines, guideline_page_claims, guideline_publications, guideline_revision_clones,
    guideline_revisions, guideline_submissions, guidelines, my_roles, permission_catalog, profile_avatars, profiles,
    role_parents, role_permissions, roles, studio_authorizations, studio_sessions,
};

pub fn routes(route: &mut Router) {
    route.prefix("/auth").group(|route| {
        route
            .post("/register", auth::register)
            .middleware(Throttle::per_minute(5).bucket("auth-register"));

        route.post("/session", auth::store_session);
        route.delete("/session", auth::logout);
        route
            .post("/session/tokens", auth::store_session_tokens)
            .middleware(Throttle::per_minute(30).bucket("auth-refresh"));

        // The old names of the three above. Remove them once the web and mobile apps have moved...
        route.post("/login", auth::login);
        route
            .post("/refresh", auth::refresh)
            .middleware(Throttle::per_minute(30).bucket("auth-refresh"));
        route.post("/logout", auth::logout);

        route
            .post("/verify-email", email_verification::store)
            .middleware(Throttle::per_minute(6).bucket("auth-verify-email"));
        route
            .post("/verify-email/resend", email_verification::resend)
            .middleware(Throttle::per_minute(3).bucket("auth-resend-otp"));

        route.prefix("/google").group(|route| {
            route.get("/redirect", google_auth::redirect);
            route.get("/callback", google_auth::callback);
        });

        route.prefix("/studio").group(studio_routes);

        route.middleware(Authenticate::via::<JwtGuard>()).group(|route| {
            route.get("/me", auth::me);
            route.post("/complete-profile", profiles::update);
        });
    });

    route.middleware(Authenticate::via::<JwtGuard>()).group(|route| {
        route.get("/permissions/catalog", permission_catalog::index);
        route.get("/audit-logs", audit_logs::index);
        route.get("/me/roles", my_roles::index);

        guideline_routes(route);

        route.patch("/profile", profiles::update);
        route.post("/profile/avatar-uploads", avatar_uploads::store);
        route.get("/profile/avatar", profile_avatars::show);
        route.put("/profile/avatar", profile_avatars::update);
        route.delete("/profile/avatar", profile_avatars::destroy);

        route.prefix("/roles").group(|route| {
            route.get("/", roles::index);
            route.post("/", roles::store);
            route.get("/{role}", roles::show);
            route.patch("/{role}", roles::update);
            route.delete("/{role}", roles::destroy);

            route.post("/{role}/permissions", role_permissions::store);
            route.delete("/{role}/permissions/{permission_node}", role_permissions::destroy);

            route.post("/{role}/parents", role_parents::store);
            route.delete("/{role}/parents/{role_parent}", role_parents::destroy);
        });

        route.prefix("/accounts").group(|route| {
            route.get("/", accounts::index);

            route.get("/{account}/permissions", account_permissions::index);
            route.post("/{account}/permissions", account_permissions::store);
            route.delete("/{account}/permissions/{permission_node}", account_permissions::destroy);

            route.post("/{account}/roles", account_roles::store);
            route.delete("/{account}/roles/{account_role}", account_roles::destroy);
        });

        alerts::routes(route);
        assistant::routes(route);
        caregivers::routes(route);
        clinic::routes(route);
        clinic_sessions::routes(route);
        closures::routes(route);
        compliance::routes(route);
        examinations::routes(route);
        files::routes(route);
        home_exercises::routes(route);
        main_doctors::routes(route);
        notifications::routes(route);
        outages::routes(route);
        patients::routes(route);
        proposals::routes(route);
        roadmaps::routes(route);
        schedule::routes(route);
        therapy_orders::routes(route);
    });

    route.fallback(async || laravel::abort(404));
}

fn studio_routes(route: &mut Router) {
    route
        .post("/authorizations", studio_authorizations::store)
        .middleware(Authenticate::via::<JwtGuard>());
    route
        .post("/session", studio_sessions::store)
        .middleware(Throttle::per_minute(10).bucket("studio-session"));
    route
        .post("/refresh", studio_sessions::refresh)
        .middleware(Throttle::per_minute(30).bucket("studio-refresh"));
    route.post("/logout", studio_sessions::logout);
}

fn guideline_routes(route: &mut Router) {
    route.get("/guidelines", guidelines::index);
    route.post("/guidelines", guidelines::store);
    route.get("/guidelines/{guideline}", guidelines::show);
    route.put("/guidelines/{guideline}", guidelines::update);
    route.delete("/guidelines/{guideline}", guidelines::destroy);
    route.post("/chat-messages", chat_messages::store).middleware((
        Throttle::per_minute(10).bucket("chat-messages"),
        // The page sends 30 messages; every token is paid for.
        LimitBody::bytes(300_000),
    ));
    route
        .post("/guidelines/{guideline}/revisions", guideline_revisions::store)
        .middleware((LimitUploads::megabytes(65), Timeout::after(5.minutes())));
    guideline_revision_routes(route);
    route.patch("/guideline-blocks/{guideline_block}", guideline_blocks::update);
    route.get("/guideline-files/{guideline_file}", guideline_files::show);
}

fn guideline_revision_routes(route: &mut Router) {
    route.get("/guideline-revisions/{guideline_revision}", guideline_revisions::show);
    route.delete(
        "/guideline-revisions/{guideline_revision}",
        guideline_revisions::destroy,
    );
    route.post(
        "/guideline-revisions/{guideline_revision}/clones",
        guideline_revision_clones::store,
    );
    route.get(
        "/guideline-revisions/{guideline_revision}/blocks",
        guideline_blocks::index,
    );
    route
        .post(
            "/guideline-revisions/{guideline_revision}/blocks",
            guideline_blocks::store,
        )
        .middleware(LimitBody::megabytes(10));
    route.put(
        "/guideline-revisions/{guideline_revision}/blank-pages",
        guideline_blank_pages::update,
    );
    route.get(
        "/guideline-revisions/{guideline_revision}/claims",
        guideline_page_claims::index,
    );
    route.post(
        "/guideline-revisions/{guideline_revision}/claims",
        guideline_page_claims::store,
    );
    route.delete(
        "/guideline-revisions/{guideline_revision}/claims",
        guideline_page_claims::destroy,
    );
    route.get(
        "/guideline-revisions/{guideline_revision}/outline",
        guideline_outlines::show,
    );
    route.post(
        "/guideline-revisions/{guideline_revision}/submission",
        guideline_submissions::store,
    );
    route.delete(
        "/guideline-revisions/{guideline_revision}/submission",
        guideline_submissions::destroy,
    );
    route.post(
        "/guideline-revisions/{guideline_revision}/change-requests",
        guideline_change_requests::store,
    );
    route.post(
        "/guideline-revisions/{guideline_revision}/approval",
        guideline_approvals::store,
    );
    route.delete(
        "/guideline-revisions/{guideline_revision}/approval",
        guideline_approvals::destroy,
    );
    route.post(
        "/guideline-revisions/{guideline_revision}/publication",
        guideline_publications::store,
    );
    route.delete(
        "/guideline-revisions/{guideline_revision}/publication",
        guideline_publications::destroy,
    );
}
