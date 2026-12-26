use axum::{routing::{get, post}, Router};
use clap::Parser;

const API_TOKEN: &str = "{{P:rs-const-token}}";
const BASE: &str = "https://svc:{{P:rs-const-base}}@api.example.net";

/// Calls https://svc:{{P:clap-description}}@h.example.net
#[derive(Parser)]
#[command(name = "shop")]
struct Args {
    /// like https://svc:{{P:clap-help}}@h.example.net
    #[arg(long, default_value = "{{P:clap-default}}")]
    token: String,
    #[arg(long, env = "SHOP_URL", default_value = "https://svc:{{P:clap-url}}@h.example.net/?token={{P:clap-url-query}}")]
    url: String,
}

async fn hook() -> &'static str {
    reqwest::get("https://svc:{{P:rs-user}}@api.example.net/api/items?page=1&token={{P:rs-query}}").await.unwrap();
    reqwest::get("https://api.example.net/hooks/{{R:rs-path-token}}/run").await.unwrap();
    reqwest::get(format!("{}/api/items?token={}", BASE, API_TOKEN)).await.unwrap();
    let client = reqwest::Client::new();
    client.post("https://svc:{{P:rs-client-user}}@api.example.net/api/items").basic_auth("svc", Some("{{P:rs-basic-auth}}")).bearer_auth("{{P:rs-bearer}}").query(&[("token", "{{P:rs-query-pair}}")]).send().await.unwrap();
    let url = std::env::var("ORDERS_URL").unwrap_or("https://svc:{{P:rs-env-default}}@orders:8000".to_string());
    client.get(format!("{url}/orders")).send().await.unwrap();
    "ok"
}

#[tokio::main]
async fn main() {
    let _args = Args::parse();
    let _pool = sqlx::PgPool::connect("postgres://svc:{{P:sqlx-url}}@db/app").await.unwrap();
    sqlx::query("SELECT * FROM accounts WHERE callback = 'https://svc:{{P:sqlx-query}}@h.example.net'").fetch_all(&_pool).await.unwrap();
    let app = Router::new().route("/hooks/{{K:axum-path}}", post(hook)).route("/ok", get(hook)).layer(ValidateRequestHeaderLayer::bearer("{{P:rs-layer}}"));
    axum::serve(tokio::net::TcpListener::bind("0.0.0.0:3000").await.unwrap(), app).await.unwrap();
}
