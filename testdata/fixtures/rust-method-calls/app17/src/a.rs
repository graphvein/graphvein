use clap::Parser;
use serde::Serialize;
use crate::other::*;

#[derive(Parser, Serialize)]
#[command(name = "x")]
#[serde(rename_all = "camelCase")]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // Kept (RM-1): both derives are listed, each feature proven on.
    i.go()
}
