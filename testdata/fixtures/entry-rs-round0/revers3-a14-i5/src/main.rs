use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

struct S {
    route_set: ToolRouter<S>,
}

#[tool_router(router = r)]
impl S {
    #[tool(description = "Returns a ratio in [0, 1).")]
    fn ratio(&self) -> String {
        println!("ran ratio");
        "ran ratio".to_string()
    }

    #[tool]
    fn other(&self) -> String {
        println!("ran other");
        "ran other".to_string()
    }

}

impl S {
    fn new() -> Self {
        let mut s = Self { route_set: Self::r() };
        s.route_set.remove_route("other");
        s
    }
}

#[tool_handler(router = self.route_set)]
impl ServerHandler for S {}

#[tokio::main]
async fn main() {
    let server = S::new();
    let running = server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
