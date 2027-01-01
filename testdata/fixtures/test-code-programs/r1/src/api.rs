use axum::{routing::get, Router};
pub fn router() -> Router { Router::new().route("/api", get(|| async { "x" })) }
