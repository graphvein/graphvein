use crate::error::AppError;
use axum::{
    extract::{FromRequestParts, Request},
    http::{header, request::Parts, StatusCode},
    middleware::Next,
    response::Response,
};

pub struct AuthUser {
    pub id: String,
}

impl<S: Send + Sync> FromRequestParts<S> for AuthUser {
    type Rejection = AppError;

    async fn from_request_parts(parts: &mut Parts, _state: &S) -> Result<Self, Self::Rejection> {
        let value = parts
            .headers
            .get(header::AUTHORIZATION)
            .and_then(|v| v.to_str().ok())
            .ok_or(AppError::MissingToken)?;
        if !value.starts_with("Bearer ") {
            return Err(AppError::MissingToken);
        }
        Ok(AuthUser { id: value[7..].to_string() })
    }
}

pub struct MaybeUser(pub Option<String>);

impl<S: Send + Sync> FromRequestParts<S> for MaybeUser {
    type Rejection = AppError;

    async fn from_request_parts(parts: &mut Parts, _state: &S) -> Result<Self, Self::Rejection> {
        if let Some(value) = parts.headers.get(header::AUTHORIZATION) {
            let text = value.to_str().map_err(|_| AppError::MissingToken)?;
            return Ok(MaybeUser(Some(text.to_string())));
        }
        Ok(MaybeUser(None))
    }
}

pub async fn check(request: Request, next: Next) -> Result<Response, StatusCode> {
    let Some(_token) = request.headers().get("authorization") else {
        return Err(StatusCode::UNAUTHORIZED);
    };
    Ok(next.run(request).await)
}

pub async fn optional_check(request: Request, next: Next) -> Result<Response, StatusCode> {
    if let Some(token) = request.headers().get("authorization") {
        if token != "good" {
            return Err(StatusCode::UNAUTHORIZED);
        }
    }
    Ok(next.run(request).await)
}
