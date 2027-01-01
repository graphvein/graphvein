use axum::{extract::Request, http::StatusCode, middleware::{from_fn, Next}, response::Response, routing::get, Router};
async fn need(req: Request, next: Next) -> Result<Response, StatusCode> {
    if req.headers().get("authorization").is_none() { return Err(StatusCode::UNAUTHORIZED); }
    Ok(next.run(req).await)
}
fn items() -> Router { Router::new().route("/x", get(|| async { "x" })) }
#[tokio::main]
async fn main() {
    let app = Router::new().nest("/open", items()).nest("/shut", items().layer(from_fn(need)));
    let l = tokio::net::TcpListener::bind("0.0.0.0:1").await.unwrap();
    axum::serve(l, app).await.unwrap();
}
