use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

struct S {
    slot_set: ToolRouter<S>,
}

#[tool_router(router = r)]
impl S {
    #[tool]
    fn e_one(&self) -> String {
        println!("ran e_one");
        "ran e_one".to_string()
    }

    #[tool]
    fn f_two(&self) -> String {
        println!("ran f_two");
        "ran f_two".to_string()
    }

}

impl S {
    fn new() -> Self {
        Self { slot_set: Self::r() }
    }
}

fn trim(s: &mut S) {
    pastey::paste! {
        s.[<slot _set>].remove_route("f_two");
    }
}

#[tool_handler(router = self.slot_set)]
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
