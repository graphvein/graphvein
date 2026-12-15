// Startup checks and router construction: clap's builder with
// debug_assert, rmcp tool routers built with `+` and `+=`, the attribute
// macros of rmcp.
use clap::{Arg, Command};
use rmcp::{handler::server::router::tool::ToolRouter, tool, tool_handler, tool_router, ServerHandler};

pub fn build() -> Command {
    let cmd = Command::new("tool")
        .version("1.0")
        .subcommand(Command::new("run").alias("r").arg(Arg::new("x").long("x")))
        .subcommand_required(true)
        .arg_required_else_help(true);
    cmd.clone().debug_assert();
    cmd
}

#[derive(Clone)]
pub struct Server {
    tool_router: ToolRouter<Server>,
}

#[tool_router]
impl Server {
    pub fn new() -> Self {
        Self { tool_router: Self::tool_router() + Self::extra_router() }
    }

    #[tool(description = "Echo", name = "echo")]
    async fn echo(&self, #[tool(param)] text: String) -> String {
        text
    }
}

#[tool_handler(router = self.tool_router)]
impl ServerHandler for Server {}

fn extend(mut r: ToolRouter<Server>) {
    r += Server::extra_router();
    r.remove_route("echo");
    let server = Server::new().serve(stdio()).await;
}
