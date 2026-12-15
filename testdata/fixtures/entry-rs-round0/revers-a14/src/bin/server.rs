use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

#[derive(Clone)]
struct S;

#[tool_router]
impl S {
    #[tool]
    fn ping(&self) -> String {
        println!("ran ping");
        "ran ping".to_string()
    }

    #[allow(dead_code)]
    #[cfg_attr(feature = "p", tool(name = "ping"))]
    fn ping2(&self) -> String {
        println!("ran ping2");
        "ran ping2".to_string()
    }
}

#[tool_handler(router = Self::tool_router())]
impl ServerHandler for S {}

#[tokio::main]
async fn main() {
    let server = S;
    let running = server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
