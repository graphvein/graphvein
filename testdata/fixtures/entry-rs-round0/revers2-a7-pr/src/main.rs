use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

#[derive(Clone)]
struct S;

#[tool_router(router = first)]
impl S {
    #[tool]
    fn a_one(&self) -> String {
        println!("ran a_one");
        "ran a_one".to_string()
    }

}

#[tool_router(router = second)]
impl S {
    #[tool]
    fn b_two(&self) -> String {
        println!("ran b_two");
        "ran b_two".to_string()
    }

}

impl S {
    fn all() -> ToolRouter<Self> {
        if std::env::args().len() < 1000 {
            return Self::first();
        }
        Self::first() + Self::second()
    }
}

#[tool_handler(router = Self::all())]
impl ServerHandler for S {}

#[tokio::main]
async fn main() {
    let server = S;
    let running = server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
