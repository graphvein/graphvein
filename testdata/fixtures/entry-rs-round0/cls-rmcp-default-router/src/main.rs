use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

#[derive(Clone)]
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

#[tool_handler]
impl ServerHandler for S {}

#[tokio::main]
async fn main() {
    let server = {
        let mut s = S { tool_router: S::tool_router() };
        s.tool_router.remove_route("b");
        s
    };
    let running = server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
