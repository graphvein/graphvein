use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

#[derive(Clone)]
struct S;

#[pmac::rename_b]
#[tool_router]
impl S {
    #[tool]
    fn a_one(&self) -> String {
        println!("ran a_one");
        "ran a_one".to_string()
    }

    #[tool]
    fn b_two(&self) -> String {
        println!("ran b_two");
        "ran b_two".to_string()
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
