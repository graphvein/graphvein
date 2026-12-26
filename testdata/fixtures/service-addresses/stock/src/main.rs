fn main() {
    let _ = reqwest::blocking::get("http://billing:8080/invoices/3");
}
