// T113: a file importing nothing external, so RM-2 applies.
use crate::cli::Cli;

pub fn autoref(c: Cli) -> u8 {
    // Kept (RM-2): Cli's derived clap traits add no method `c1`.
    c.c1()
}

pub fn trait_name(c: Cli) -> u8 {
    // D: `command` is a method name of clap's `CommandFactory`.
    c.command()
}
