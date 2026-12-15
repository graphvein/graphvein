use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

struct I2(ToolRouter<I2>);

#[tool_router(router = r)]
impl I2 {
    #[tool]
    fn c_one(&self) -> String {
        println!("ran c_one");
        "ran c_one".to_string()
    }

    #[tool]
    fn d_two(&self) -> String {
        println!("ran d_two");
        "ran d_two".to_string()
    }

}

#[tool_handler(router = self.0)]
impl ServerHandler for I2 {}

#[tokio::main]
async fn main() {
    let server = {
        let mut s = I2(I2::r());
        s.0.remove_route("d_two");
        s
    };
    let running = server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
