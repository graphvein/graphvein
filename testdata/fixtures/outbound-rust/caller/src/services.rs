use reqwest::blocking;

// env! (OB-E4): a compile-time environment base; concat! of literals.
pub fn build_info() {
    let _ = blocking::get(format!("{}/info", env!("BUILD_API")));
    let _ = blocking::get(concat!("http://inventory:8080", "/health"));
}

// reqwest parses the URL: the dot segments are removed, linked to
// GET /health. ureq sends them as written: not read.
pub fn dots() {
    let _ = blocking::get("http://inventory:8080/api/../health");
    let _ = ureq::get("http://inventory:8080/api/../health").call();
}

// format! keeps the double slash: `//users` matches no route.
pub fn double_slash() {
    let _ = blocking::get(format!("{}/users", "http://inventory:8080/"));
}

// A format spec is not read (OB-A6).
pub fn debug_format(id: u32) {
    let _ = blocking::get(format!("http://inventory:8080/items/{:?}", id));
}

// Planted values: credentials in a literal URL (masked), and the default
// of a secret-looking variable (withheld).
pub fn planted() {
    let _ = blocking::get("https://deploy:hunter2-planted@api.example.net/private");
    let token = std::env::var("API_TOKEN_URL").unwrap_or("https://s3cr3t-planted.example.org".to_string());
    let _ = blocking::get(format!("{}/v1/check", token));
}

// A client built with its builder; Url::join with a rooted reference on
// an environment base replaces the base's path.
pub fn ledger() -> Result<(), Box<dyn std::error::Error>> {
    let client = blocking::Client::builder().build()?;
    let base = url::Url::parse(&std::env::var("LEDGER_URL")?)?;
    client.get(base.join("/v1/balance")?).send()?;
    Ok(())
}
