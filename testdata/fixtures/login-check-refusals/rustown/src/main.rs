use axum::{extract::{Request, State}, http::{HeaderMap, StatusCode}, middleware::{from_fn, Next}, response::{IntoResponse, Response}, routing::get, Json, Router};
use external_auth::Verifier;

enum ApiError { NoKey, Broken }

impl ApiError {
    fn into_native_response(self) -> Response {
        match self {
            ApiError::NoKey => (StatusCode::UNAUTHORIZED, "no key").into_response(),
            ApiError::Broken => (StatusCode::INTERNAL_SERVER_ERROR, "broken").into_response(),
        }
    }
    fn status(&self) -> StatusCode {
        match self {
            ApiError::NoKey => StatusCode::UNAUTHORIZED,
            ApiError::Broken => StatusCode::INTERNAL_SERVER_ERROR,
        }
    }
}

fn key(headers: &HeaderMap) -> Result<String, ApiError> {
    match headers.get("authorization") {
        Some(v) => Ok(v.to_str().unwrap().to_string()),
        None => Err(ApiError::NoKey),
    }
}

fn to_answer(e: ApiError) -> Response { e.into_native_response() }

async fn own_method(headers: HeaderMap) -> Response {
    let key = match key(&headers) {
        Ok(k) => k,
        Err(e) => return e.into_native_response(),
    };
    Json(key).into_response()
}

async fn function_of_error(headers: HeaderMap) -> Response {
    let key = match key(&headers) {
        Ok(k) => k,
        Err(e) => return to_answer(e),
    };
    Json(key).into_response()
}

async fn status_of_error(headers: HeaderMap) -> Response {
    match key(&headers) {
        Ok(k) => Json(k).into_response(),
        Err(e) => (e.status(), "no").into_response(),
    }
}

async fn trait_method(headers: HeaderMap) -> Response {
    match key(&headers) {
        Ok(k) => Json(k).into_response(),
        Err(e) => e.render_error(),
    }
}

async fn if_let(headers: HeaderMap) -> Response {
    if let Err(e) = key(&headers) {
        return e.into_native_response();
    }
    Json(1).into_response()
}

async fn kept(headers: HeaderMap) -> Response {
    let answer = match key(&headers) {
        Ok(k) => Json(k).into_response(),
        Err(e) => e.render_error(),
    };
    answer
}

async fn mapped(headers: HeaderMap) -> Result<Json<String>, Response> {
    let k = key(&headers).map_err(|e| e.into_native_response())?;
    Ok(Json(k))
}

async fn mapped_unread(headers: HeaderMap) -> Result<Json<String>, Response> {
    let k = key(&headers).map_err(ApiError::render_error)?;
    Ok(Json(k))
}

async fn unread_headers(State(v): State<Verifier>, headers: HeaderMap) -> Result<Json<i32>, StatusCode> {
    v.verify(&headers).await?;
    Ok(Json(1))
}

async fn unread_function(headers: HeaderMap) -> Result<Json<i32>, StatusCode> {
    external_auth::check(&headers)?;
    Ok(Json(1))
}

async fn unread_value(headers: HeaderMap) -> Result<Json<i32>, StatusCode> {
    external_auth::check_key(headers.get("authorization"))?;
    Ok(Json(1))
}

async fn layer(request: Request, next: Next) -> Response {
    if let Err(e) = key(request.headers()) {
        return e.render_error();
    }
    next.run(request).await
}

async fn plain() -> &'static str { "x" }

async fn main() {
    let app = Router::new()
        .route("/seen/own_method", get(own_method))
        .route("/seen/function_of_error", get(function_of_error))
        .route("/seen/status_of_error", get(status_of_error))
        .route("/unknown/trait_method", get(trait_method))
        .route("/seen/if_let", get(if_let))
        .route("/unknown/kept", get(kept))
        .route("/seen/mapped", get(mapped))
        .route("/unknown/mapped_unread", get(mapped_unread))
        .route("/unknown/unread_headers", get(unread_headers))
        .route("/unknown/unread_function", get(unread_function))
        .route("/unknown/unread_value", get(unread_value))
        .route("/none/plain", get(plain))
        .route("/unknown/layer", get(plain).layer(from_fn(layer)));
    axum::serve(listen().await, app).await.unwrap();
}
