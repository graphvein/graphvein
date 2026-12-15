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

fn gamma() {
    println!("ran gamma");
}

fn main() {
    #[derive(Parser)]
    struct Cli {
        #[command(subcommand)]
        cmd: Local,
    }
    #[derive(Subcommand)]
    enum Local {
        Gamma,
    }
    let cli = Cli::parse();
    match cli.cmd {
        Local::Gamma => gamma(),
    }
    let _ = (Cmd::Alpha, Cmd::Beta, alpha as fn(), beta as fn());
}
