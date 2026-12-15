use axum::routing::{get, post};
use axum::Router;

async fn item() -> &'static str { "item" }
async fn create() -> &'static str { "created" }
async fn health() -> &'static str { "ok" }

pub fn app() -> Router {
    Router::new()
        .route("/items/{id}", get(item))
        .route("/items", post(create))
        .route("/health", get(health))
}

fn main() {}
