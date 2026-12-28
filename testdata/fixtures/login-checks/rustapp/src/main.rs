mod auth;
mod error;

use auth::{check, optional_check, AuthUser, MaybeUser};
use axum::{extract::Path, http::HeaderMap, http::StatusCode, middleware, routing::get, Json, Router};
use error::AppError;
use tower_http::trace::TraceLayer;

async fn list() -> Json<Vec<String>> {
    Json(vec![])
}

async fn mine(user: AuthUser) -> Json<String> {
    Json(user.id)
}

async fn maybe(user: MaybeUser) -> Json<bool> {
    Json(user.0.is_some())
}

async fn option(user: Option<AuthUser>) -> Json<bool> {
    Json(user.is_some())
}

async fn in_handler(headers: HeaderMap) -> Result<Json<bool>, AppError> {
    let token = headers.get("authorization").ok_or(AppError::MissingToken)?;
    Ok(Json(!token.is_empty()))
}

async fn matched(headers: HeaderMap) -> Result<Json<bool>, StatusCode> {
    match headers.get("authorization") {
        Some(_) => Ok(Json(true)),
        None => Err(StatusCode::UNAUTHORIZED),
    }
}

async fn item(Path(id): Path<String>) -> Result<Json<String>, AppError> {
    if id.is_empty() {
        return Err(AppError::NotFound);
    }
    Ok(Json(id))
}

async fn forbidden(Path(id): Path<String>) -> Result<Json<String>, AppError> {
    if id == "1" {
        return Err(AppError::Forbidden);
    }
    Ok(Json(id))
}

#[tokio::main]
async fn main() {
    let layered = Router::new()
        .route("/seen/layer", get(list))
        .route_layer(middleware::from_fn(check));
    let loose = Router::new()
        .route("/none/layer", get(list))
        .route_layer(middleware::from_fn(optional_check));
    let app = Router::new()
        .route("/none/open", get(list))
        .route("/none/closure", get(move || std::future::ready("metrics")))
        .route("/unknown/closure", get(|headers: HeaderMap| async move { seen(headers) }))
        .route("/none/maybe", get(maybe))
        .route("/none/option", get(option))
        .route("/none/item/{id}", get(item))
        .route("/seen/extractor", get(mine))
        .route("/seen/handler", get(in_handler))
        .route("/seen/match", get(matched))
        .route("/unknown/forbidden/{id}", get(forbidden))
        .merge(layered)
        .merge(loose)
        .layer(TraceLayer::new_for_http());
    let listener = tokio::net::TcpListener::bind("127.0.0.1:3000").await.unwrap();
    axum::serve(listener, app).await.unwrap();
}
