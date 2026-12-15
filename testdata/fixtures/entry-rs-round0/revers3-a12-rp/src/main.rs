use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

struct S {
    route_set: ToolRouter<S>,
}

#[tool_router(router = r)]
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

impl S {
    fn new() -> Self {
        Self { route_set: Self::r() }
    }
}

include!("../tests/helper.rs");

#[tool_handler(router = self.route_set)]
impl ServerHandler for S {}

#[tokio::main]
async fn main() {
    let server = {
        let mut s = S::new();
        trim(&mut s);
        s
    };
    let running = server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
