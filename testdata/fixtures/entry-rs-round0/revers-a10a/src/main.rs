use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

#[derive(Clone, Default)]
struct S {
    tool_router: ToolRouter<S>,
}

#[tool_router]
impl S {
    #[tool]
    fn a(&self) -> String {
        println!("ran a");
        "ran a".to_string()
    }

    #[tool]
    fn b(&self) -> String {
        println!("ran b");
        "ran b".to_string()
    }

}

#[allow(dead_code)]
impl S {
    fn new() -> Self {
        Self { tool_router: Self::tool_router() }
    }
}

#[tool_handler(router = self.tool_router)]
impl ServerHandler for S {}

#[tokio::main]
async fn main() {
    let server = S::default();
    let running = server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
