// Bindings with scopes and shadowing: let, patterns, match, for, closures,
// a macro-introduced binding, local items, a local std module, inherent
// methods shadowing trait methods.
use clap::Parser;

mod std {
    pub mod env {
        pub fn args() -> Vec<String> { vec![] }
    }
}

fn shadow(cli: Cli) {
    let cli = Cli::parse_from(["tool", "run"]);
    let (cli, mut other) = (cli, 1);
    {
        let cli = 3;
        use_it(cli);
    }
    for cli in 0..3 {
        use_it(cli);
    }
    match other {
        cli @ 1..=5 => use_it(cli),
        ref mut cli => use_it(*cli),
    }
    let f = |cli: u8| cli + 1;
    tokio::pin!(cli);
    my_macro!(let cli = 4);
    fn local() -> u8 { 1 }
    struct Local;
    let args = std::env::args();
}

struct Cli;
impl Cli {
    fn parse() -> Self { Cli }
}
trait MyParse { fn parse() -> Self; }
type Alias = Cli;
impl Alias {
    fn try_parse() -> Self { Cli }
}
