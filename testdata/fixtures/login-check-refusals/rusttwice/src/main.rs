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

// Every call makes a router of its own.
fn items() -> Router {
    Router::new().route("/items", get(list))
}

fn empty() -> Router {
    Router::new()
}

fn protect(router: Router) -> Router {
    router.layer(from_fn(require_user))
}

fn protect_when(on: bool, router: Router) -> Router {
    if on { router.layer(from_fn(require_user)) } else { router }
}

// What it makes of the router is not read.
fn versioned(router: Router) -> Router {
    Router::new().nest("/v1", router)
}

fn posts() -> Router {
    Router::new().route("/posts", get(list))
}

fn drafts() -> Router {
    Router::new().route("/drafts", get(list))
}

fn notes() -> Router {
    Router::new().route("/unknown/notes", get(list))
}

fn tags() -> Router {
    let tags = Router::new().route("/tags", get(list));
    tags
}

async fn main() {
    let closed = items().layer(from_fn(require_user));
    let open = items();
    let users = empty().route("/list", get(list)).layer(from_fn(require_user));
    let visitors = empty().route("/all", get(list));
    let app = Router::new()
        .nest("/unknown/closed", closed)
        .nest("/unknown/open", open)
        .nest("/seen/users", users)
        .nest("/none/visitors", visitors)
        .nest("/seen/given", protect(posts()))
        .nest("/unknown/when", protect_when(debug(), drafts()))
        .nest("/unknown/made", versioned(notes()))
        .nest("/none/tags", tags());
    axum::serve(listen().await, app).await.unwrap();
}
