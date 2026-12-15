use clap::Parser;

mod cmds {
    #[derive(clap::Subcommand)]
    pub enum Commands {
        Alpha,
        Beta,
    }
}

#[cfg(feature = "alt")]
mod alt {
    #[derive(clap::Subcommand)]
    pub enum Commands {
        Alpha,
        Gamma,
    }
}

mod handlers {
    pub fn handle() {
        println!("ran handlers_handle");
    }
}

#[cfg(feature = "alt")]
mod alt_handlers {
    pub fn handle() {
        println!("ran alt_handle");
    }
}

use cmds::*;
#[cfg(feature = "alt")]
use alt::Commands;
use handlers::*;
#[cfg(feature = "alt")]
use alt_handlers::handle;

#[derive(Parser)]
#[command(name = "a11")]
struct Cli {
    #[command(subcommand)]
    cmd: Commands,
}

fn other() {
    println!("ran other");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Commands::Alpha => handle(),
        _ => other(),
    }
}
