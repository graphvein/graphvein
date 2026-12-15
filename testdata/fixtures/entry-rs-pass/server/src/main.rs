use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

/// An rmcp server: one router served by the default `Self::tool_router()`,
/// a tool with a literal name and annotations; `#[tokio::main]` is an
/// attribute macro the rows do not read.
#[derive(Clone)]
struct Server;

#[tool_router]
impl Server {
    #[tool(name = "status", annotations(read_only_hint = true))]
    fn status(&self) -> String {
        "ok".to_string()
    }

    #[tool]
    fn ping(&self) -> String {
        "pong".to_string()
    }
}

#[tool_handler]
impl ServerHandler for Server {}

#[tokio::main]
async fn main() {
    let running = Server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
