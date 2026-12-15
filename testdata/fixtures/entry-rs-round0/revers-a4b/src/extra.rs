use clap::Parser;

#[derive(Parser)]
#[command(name = "extra")]
pub struct Extra {
    #[arg(long)]
    deep: bool,
}

pub fn run() {
    let e = Extra::parse();
    println!("ran extra {}", e.deep);
}
