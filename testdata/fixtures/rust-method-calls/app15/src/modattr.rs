// pm's `command` attribute (named like clap's helper) on the module swaps
// Ra2 for Rb2 in it: the field below becomes an Rb2.
use pm::command;

#[command]
pub mod clap_mod {
    use clap::Parser;

    #[derive(Parser)]
    pub struct Cli {
        #[arg(skip)]
        pub f: crate::Ra2,
    }
}
