use clap::{Parser, Subcommand};

#[derive(Parser)]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Alpha,
    Beta,
}

fn alpha() {
    println!("ran alpha");
}

fn beta() {
    println!("ran beta");
}

fn takes(_n: u8) {
    println!("ran takes");
}

fn load() -> Result<u8, String> {
    Err("no config".to_string())
}

fn main() -> Result<(), String> {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Alpha => takes(std::process::exit(0)),
        Cmd::Beta => takes(load()?),
    }
    let _ = (alpha as fn(), beta as fn());
    Ok(())
}
