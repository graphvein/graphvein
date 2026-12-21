use reqwest::blocking;

fn main() {
    let _ = blocking::Client::new().post(format!("{}/events", std::env::var("EVENTS_API").unwrap())).send();
}
