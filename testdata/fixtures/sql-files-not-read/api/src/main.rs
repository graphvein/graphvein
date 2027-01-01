use sqlx::migrate::Migrator;
use std::path::Path;

async fn start(pool: sqlx::PgPool) -> Result<(), Box<dyn std::error::Error>> {
    // sqlx::migrate!("./db/old") was here.
    sqlx::migrate!("./db/changes").run(&pool).await?;
    Migrator::new(Path::new("./ops/steps")).await?.run(&pool).await?;
    Ok(())
}

fn main() {}
