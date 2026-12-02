use laravel::Application;
use laravel::foundation::ApplicationBuilder;

use crate::config::hosts::Hosts;
use crate::routes;

pub fn configure() -> ApplicationBuilder {
    Application::configure()
        .with_migrations(laravel::db::migrations!("database/migrations"))
        .with_schema(laravel::db::schema!("database/schema"))
        .with_routing(|routing, _| {
            routing.api(routes::api::routes).health("/up");
        })
        .with_middleware(|middleware, config| {
            let hosts = &config.section::<Hosts>().trusted;
            if !hosts.is_empty() {
                middleware.trust_hosts(hosts.clone());
            }
        })
}

pub fn create() -> Application {
    configure().create()
}
