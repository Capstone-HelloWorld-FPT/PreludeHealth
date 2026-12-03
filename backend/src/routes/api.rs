use laravel::auth::Authenticate;
use laravel::http::middleware::Throttle;
use laravel::prelude::*;

use crate::http::guards::JwtGuard;
use crate::http::handlers::{auth, email_verification, google_auth, profile_completions};

pub fn routes(route: &mut Router) {
    route.prefix("/auth").group(|route| {
        route
            .post("/register", auth::register)
            .middleware(Throttle::per_minute(5).bucket("auth-register"));
        route.post("/login", auth::login);
        route
            .post("/verify-email", email_verification::store)
            .middleware(Throttle::per_minute(6).bucket("auth-verify-email"));
        route
            .post("/verify-email/resend", email_verification::resend)
            .middleware(Throttle::per_minute(3).bucket("auth-resend-otp"));
        route
            .post("/refresh", auth::refresh)
            .middleware(Throttle::per_minute(30).bucket("auth-refresh"));
        route.post("/logout", auth::logout);

        route.prefix("/google").group(|route| {
            route.get("/redirect", google_auth::redirect);
            route.get("/callback", google_auth::callback);
        });

        route.middleware(Authenticate::via::<JwtGuard>()).group(|route| {
            route.get("/me", auth::me);
            route.post("/complete-profile", profile_completions::store);
        });
    });

    route.fallback(async || laravel::abort(404));
}
