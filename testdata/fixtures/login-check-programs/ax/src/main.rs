use axum::{extract::{Request, State}, http::{HeaderMap, StatusCode}, middleware::{from_fn, Next}, response::{IntoResponse, Response}, routing::{get, MethodRouter}, Json, Router};
mod other;
enum ApiError { NoKey, Broken, Limit }
impl ApiError {
    fn soft(self) -> Response { match self { ApiError::NoKey => (StatusCode::OK, "guest").into_response(), _ => (StatusCode::INTERNAL_SERVER_ERROR, "b").into_response() } }
    fn hard(self) -> Response { match self { ApiError::NoKey => (StatusCode::UNAUTHORIZED, "no").into_response(), _ => (StatusCode::OK, "b").into_response() } }
    fn log(&self) { println!("missing"); }
}
fn key(h: &HeaderMap) -> Result<String, ApiError> { match h.get("authorization") { Some(v) => Ok(v.to_str().unwrap().to_string()), None => Err(ApiError::NoKey) } }
async fn auth(request: Request, next: Next) -> Result<Response, StatusCode> { if request.headers().get("authorization").is_none() { return Err(StatusCode::UNAUTHORIZED); } Ok(next.run(request).await) }
async fn trace(request: Request, next: Next) -> Response { let _ = key(request.headers()); next.run(request).await }
async fn trace_log(request: Request, next: Next) -> Response { if let Err(e) = key(request.headers()) { e.log(); } next.run(request).await }
async fn list() -> &'static str { "[]" }
async fn soft(headers: HeaderMap) -> Response { match key(&headers) { Ok(k) => Json(k).into_response(), Err(e) => e.soft() } }
async fn hard(headers: HeaderMap) -> Response { match key(&headers) { Ok(k) => Json(k).into_response(), Err(e) => e.hard() } }
async fn dropped(headers: HeaderMap) -> Response { if let Err(e) = key(&headers) { let _ = e.hard(); } Json(1).into_response() }
async fn okd(headers: HeaderMap) -> Response { let k = key(&headers).ok(); Json(k).into_response() }
async fn unwrap_or(headers: HeaderMap) -> Response { let k = key(&headers).unwrap_or_else(|_| "guest".to_string()); Json(k).into_response() }
async fn other_err(headers: HeaderMap) -> Response { let k = key(&headers).map_err(|_| ApiError::Limit); match k { Ok(_) => Json(1).into_response(), Err(ApiError::Limit) => Json(2).into_response(), Err(e) => e.hard() } }
fn items() -> Router { Router::new().route("/items", get(list)) }
fn protect(r: Router) -> Router { r.layer(from_fn(auth)) }
fn traced(r: Router) -> Router { r.layer(from_fn(trace)) }
fn maybe(r: Router, on: bool) -> Router { if on { r.layer(from_fn(auth)) } else { r } }
fn one(p: &str) -> Router { Router::new().route(p, get(list)) }
fn mr() -> MethodRouter { get(list) }
fn base() -> Router { Router::new().route("/early", get(list)).layer(from_fn(auth)).route("/late", get(list)) }
fn state() -> Router { let r = Router::new().route("/a", get(list)); let r = r.layer(from_fn(auth)); r.route("/b", get(list)) }
async fn main() {
    let app = Router::new()
        .nest("/s/protect", protect(items()))
        .nest("/p/traced", traced(items()))
        .nest("/p/tracelog", Router::new().route("/x", get(list)).layer(from_fn(trace_log)))
        .nest("/p/maybe", maybe(Router::new().route("/m", get(list)), false))
        .nest("/s/maybe", maybe(Router::new().route("/m", get(list)), true))
        .nest("/p/plain", Router::new().route("/n", get(list)))
        .nest("/mix/base", base())
        .nest("/mix/state", state())
        .nest("/s/base2", base().layer(from_fn(auth)))
        .route("/s/mr", mr().layer(from_fn(auth)))
        .route("/p/mr", mr())
        .merge(Router::new().route("/p/merged", get(list)))
        .merge(Router::new().route("/s/merged", get(list)).layer(from_fn(auth)))
        .route("/p/soft", get(soft)).route("/s/hard", get(hard)).route("/p/dropped", get(dropped)).route("/p/okd", get(okd)).route("/p/unwrap_or", get(unwrap_or)).route("/p/other_err", get(other_err))
        .route("/s/routelayer", get(list)).route_layer(from_fn(trace))
        .nest("/p/fromother", other::api(false))
        .nest("/s/fromother", other::api(true));
    let app = app.route("/p/after", get(list));
    axum::serve(listen().await, app).await.unwrap();
}
