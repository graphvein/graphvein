fn main() {
    let secret = std::env::var("RUST_SECRET").unwrap_or("planted-rust-1".to_string());
}
