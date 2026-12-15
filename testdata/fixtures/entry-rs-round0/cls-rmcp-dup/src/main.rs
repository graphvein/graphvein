use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

#[derive(Clone)]
struct S;

#[tool_router(router = one)]
impl S {
    #[tool(name = "x")]
    fn x_first(&self) -> String {
        println!("ran x_first");
        "ran x_first".to_string()
    }
}

#[tool_router(router = two)]
impl S {
    #[tool(name = "x")]
    fn x_second(&self) -> String {
        println!("ran x_second");
        "ran x_second".to_string()
    }
}

#[tool_handler(router = (Self::one() + Self::two()))]
impl ServerHandler for S {}

#[tokio::main]
async fn main() {
    let server = S;
    let running = server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
