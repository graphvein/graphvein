use axum::{
    http::StatusCode,
    response::{IntoResponse, Response},
};

pub enum AppError {
    MissingToken,
    Forbidden,
    NotFound,
}

impl IntoResponse for AppError {
    fn into_response(self) -> Response {
        match self {
            AppError::MissingToken => (StatusCode::UNAUTHORIZED, "login").into_response(),
            AppError::Forbidden => (StatusCode::FORBIDDEN, "no").into_response(),
            AppError::NotFound => StatusCode::NOT_FOUND.into_response(),
        }
    }
}
