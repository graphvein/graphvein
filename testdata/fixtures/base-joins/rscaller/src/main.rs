use reqwest::{Client, Url};
use std::env;

async fn formatted(client: &Client) {
    let base = env::var("BILLING_URL").unwrap();
    client.post(format!("{}/charge", base)).send().await.unwrap();
}

async fn plain(client: &Client) {
    let base = env::var("PLAIN_URL").unwrap();
    client.post(format!("{}/charge", base)).send().await.unwrap();
}

async fn joined(client: &Client) {
    let base = Url::parse(&env::var("API_URL").unwrap()).unwrap();
    client.post(base.join("/charge").unwrap()).send().await.unwrap();
}

#[tokio::main]
async fn main() {
    let client = Client::new();
    formatted(&client).await;
    plain(&client).await;
    joined(&client).await;
}
