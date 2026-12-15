use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::{tool, tool_handler, tool_router, ServerHandler, ServiceExt};

#[derive(Clone)]
struct S {
    routes: ToolRouter<S>,
    wide: bool,
}

#[tool_router(router = first)]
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

#[tool_router(router = second)]
impl S {
    #[tool]
    fn c(&self) -> String {
        println!("ran c");
        "ran c".to_string()
    }

    #[tool]
    fn d(&self) -> String {
        println!("ran d");
        "ran d".to_string()
    }
}

impl S {
    fn wide_router() -> ToolRouter<Self> {
        Self::first() + Self::second()
    }

    fn narrow_router() -> ToolRouter<Self> {
        let mut router = Self::first() + Self::second();
        router.remove_route("d");
        router
    }

    fn new(wide: bool) -> Self {
        if wide {
            Self { routes: Self::wide_router(), wide }
        } else {
            Self { routes: Self::narrow_router(), wide }
        }
    }

    fn trim(mut self) -> Self {
        if !self.wide {
            self.routes.map.remove("b");
        }
        self
    }
}

#[tool_handler(router = self.routes)]
impl ServerHandler for S {}

#[tokio::main]
async fn main() {
    let wide = std::env::var_os("WIDE").is_some();
    let server = S::new(wide).trim();
    let running = server.serve(rmcp::transport::stdio()).await.expect("serve");
    let _ = running.waiting().await;
}
