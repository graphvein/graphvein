use axum::{extract::Request, http::StatusCode, middleware::{from_fn, Next}, response::Response, routing::get, Router};

async fn require_user(request: Request, next: Next) -> Result<Response, StatusCode> {
    if request.headers().get("authorization").is_none() {
        return Err(StatusCode::UNAUTHORIZED);
    }
    Ok(next.run(request).await)
}

async fn list() -> &'static str {
    "[]"
}

fn items() -> Router {
    Router::new().route("/items/{id}", get(list))
}

async fn main() {
    let app = Router::new()
        .nest("/seen", items().layer(from_fn(require_user)))
        .nest("/none", items());
    axum::serve(listen().await, app).await.unwrap();
}
