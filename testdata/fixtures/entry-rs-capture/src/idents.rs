// Identifiers and literals: raw identifiers, non-ASCII identifiers (NFC),
// string escapes, raw strings, byte and C strings, char literals,
// negative literals.
use clap::Command;

fn r#match(r#type: u8) {
    let café = 1;
    let café = 2;
    let s = "tab\tquote\" unicode \u{e9} continued \
             line";
    let raw = r#"raw "quoted" text"#;
    let bytes = b"bytes";
    let c = c"cstr";
    let ch = '\n';
    let neg = -5;
    Command::new("é").name(r"x\y");
}
