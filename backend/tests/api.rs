use laravel::testing::prelude::*;

#[laravel::test]
async fn the_health_check_responds(app: Application) {
    app.get("/up").await.assert_ok();
}

#[laravel::test]
async fn unknown_api_routes_return_json_not_found(app: Application) {
    app.get("/api/does-not-exist")
        .await
        .assert_not_found()
        .assert_json(json!({ "message": "Not Found" }));
}
