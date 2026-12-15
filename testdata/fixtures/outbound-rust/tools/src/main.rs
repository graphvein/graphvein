// reqwest is no dependency of this package: nothing here is a call.
async fn undeclared() {
    let _ = reqwest::get("https://api.github.com/zen").await;
}

fn main() {}
