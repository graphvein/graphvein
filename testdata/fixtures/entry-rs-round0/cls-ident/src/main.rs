use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "ident")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    r#Type,
    Größe,
    r#Loop,
}

fn ty() {
    println!("ran ty");
}

fn size() {
    println!("ran size");
}

fn lp() {
    println!("ran lp");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::r#Type => ty(),
        Cmd::Größe => size(),
        Cmd::r#Loop => lp(),
    }
}
