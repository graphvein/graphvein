mod api;
#[tokio::main]
async fn main() { let l = tokio::net::TcpListener::bind("0.0.0.0:1").await.unwrap(); axum::serve(l, api::router()).await.unwrap(); }
