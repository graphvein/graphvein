use clap::{Parser, Subcommand};

#[derive(Parser)]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Alpha,
}

fn alpha() {
    println!("ran alpha");
}

struct Note;

impl Drop for Note {
    fn drop(&mut self) {
        eprintln!("dropped");
    }
}

fn main() {
    let _ = Note;
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Alpha => alpha(),
    }
}
