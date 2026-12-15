use http_body_util::Empty;
use hyper::{Method, Request};
use reqwest::Client;

pub const RELEASES: &str = "https://api.github.com/repos/graphvein/graphvein/releases";
const STATUS_BASE: &str = "https://status.rust-lang.org/api/";

pub struct Inventory {
    client: Client,
    base: String,
}

pub struct Wrapper;

impl Inventory {
    // OB-RS2, OB-A7: a base read from a struct field (a configuration
    // value): unplaced.
    pub async fn orders(&self) -> reqwest::Result<reqwest::Response> {
        self.client.post(format!("{}/orders", self.base)).json(&()).send().await
    }

    // OB-RS2 on a field, OB-E4 with a default, SI-2: linked.
    pub async fn item(&self, id: u32) -> reqwest::Result<reqwest::Response> {
        let base = std::env::var("INVENTORY_URL").unwrap_or_else(|_| "http://inventory:8080".to_string());
        self.client.get(format!("{}/items/{}", base, id)).send().await
    }
}

// OB-RS1, OB-RS5 (a constant), SI-E1.
pub async fn releases() -> reqwest::Result<reqwest::Response> {
    reqwest::get(RELEASES).await
}

// OB-RS1 blocking, OB-RS6: Url::join on a literal base, SI-E1.
pub fn status() -> Result<(), Box<dyn std::error::Error>> {
    let url = url::Url::parse(STATUS_BASE)?.join("v2/summary.json")?;
    reqwest::blocking::get(url.as_str())?;
    Ok(())
}

// OB-RS3 module function, SI-1: linked to GET /health.
pub fn health() -> Result<(), ureq::Error> {
    ureq::get("http://inventory:8080/health").call()?;
    Ok(())
}

// OB-RS3 on an agent, format! with a literal host that no service names.
pub fn charge(id: u32) {
    let agent = ureq::agent();
    let _ = agent.post(&format!("http://payments:9000/charge/{}", id)).send_empty();
}

// OB-RS4: a hyper request built with a literal URI and sent: linked to
// POST /items.
pub async fn create(client: &hyper_util::client::legacy::Client<(), Empty<bytes::Bytes>>) {
    let req = Request::builder().method(Method::POST).uri("http://inventory:8080/items").body(Empty::new()).unwrap();
    let _ = client.request(req).await;
}

// OB-RS4 refused: a URI that is not a literal (OB-U hyper_uri_not_literal).
pub async fn forward(client: &hyper_util::client::legacy::Client<(), Empty<bytes::Bytes>>, target: String) {
    let req = Request::builder().uri(target).body(Empty::new()).unwrap();
    let _ = client.request(req).await;
}

// The branch rule: one alternative per arm (SI-V19).
pub async fn charges(c: &Client, live: bool) {
    let base = if live { "https://api.stripe.com" } else { "http://inventory:8080" };
    let _ = c.get(format!("{base}/v1/charges")).send().await;
}

// A builder stored to a local, changed by builder methods and sent:
// one call, linked to GET /items/{id} through the environment.
pub async fn remove(c: &Client, token: Option<String>) {
    let mut req = c.delete(format!("{}/items/{}", std::env::var("INVENTORY_URL").unwrap(), 7));
    if let Some(t) = token {
        req = req.bearer_auth(t);
    }
    let _ = req.send().await;
}

// OB-U: a builder that is never sent, and a receiver no row proves.
pub fn unsent(c: &Client, w: &Wrapper) {
    let _b = c.get("http://inventory:8080/items/1");
    let _ = w.get("http://inventory:8080/health").send();
}

impl Wrapper {
    fn get(&self, _u: &str) -> Self { Wrapper }
    fn send(&self) {}
}
