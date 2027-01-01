use axum::{routing::get, Router, middleware::from_fn};
use crate::{auth, list};
pub fn api(secure: bool) -> Router { let mut r = Router::new().route("/o", get(list)); if secure { r = r.layer(from_fn(auth)); } r }
