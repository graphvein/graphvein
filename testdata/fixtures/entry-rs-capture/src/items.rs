//! Items: structs, enums, traits, impls, aliases, consts, statics, modules,
//! use trees, extern crates, extern blocks, macro_rules, a union (refused).
use clap::{Parser, Subcommand as Sub, self};
use crate::a::{b::*, c as d, self};
pub(crate) use ::std::env;
extern crate clap as cl;

#[derive(Parser, Debug)]
#[command(name = "tool", version, about = "x")]
pub struct Cli {
    /// Verbose.
    #[arg(short, long, cfg_attr(feature = "x", hide = true))]
    verbose: bool,
    #[command(subcommand)]
    pub cmd: Option<Cmd>,
    #[cfg(feature = "extra")]
    extra: Vec<String>,
}

#[derive(Subcommand)]
enum Cmd {
    /// Build.
    #[command(alias = "b", visible_alias = "bld")]
    Build { #[arg(long)] release: bool },
    Run(RunArgs),
    #[cfg(not(any(unix, target_os = "wasi")))]
    Win,
    #[command(external_subcommand)]
    External(Vec<std::ffi::OsString>),
    Unit = 3,
}

struct RunArgs(pub String, u8);
struct Marker;
union Bits { a: u32, b: f32 }

type Router<S> = ToolRouter<S>;
const NAME: &str = "tool";
static mut COUNT: u32 = 0;
static GLOBAL: std::sync::LazyLock<String> = std::sync::LazyLock::new(|| String::from(NAME));

pub trait Runner {
    fn run(&self) -> u8;
    fn parse() -> Self where Self: Sized { todo!() }
}

impl<T: Clone> Runner for Wrapper<T> {
    fn run(&self) -> u8 { 0 }
}

impl Cli {
    pub fn parse() -> Self { Cli { verbose: false, cmd: None } }
}

unsafe impl Send for Marker {}
impl !Sync for Marker {}

#[cfg(test)]
mod tests {
    #![allow(unused)]
    use super::*;
    #[test]
    fn t() {}
}

#[path = "other/place.rs"]
mod moved;

extern "C" {
    fn ext(x: i32) -> i32;
}

#[macro_export]
macro_rules! cmd {
    ($name:literal) => { Command::new($name) };
    ($name:literal, $($sub:expr),* $(,)?) => { Command::new($name)$(.subcommand($sub))* };
}

cmd!("item-level");
