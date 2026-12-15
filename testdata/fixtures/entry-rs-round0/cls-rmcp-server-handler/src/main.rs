use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_router, ServerHandler, ServiceExt};

#[derive(Clone)]
struct S;

#[tool_router(server_handler)]
impl S {
    #[tool]
    fn a(&self) -> String {
        println!("ran a");
        "ran a".to_string()
    }

}

#[tokio::main]
async fn main() {
    let server = S;
    let running = server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
