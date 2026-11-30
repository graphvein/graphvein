// T109 Revision 2: reviewed attribute macros on the enclosing function.

use pm::instrument;

pub struct T1;

impl T1 {
    pub fn t(&self) -> u8 {
        71
    }
}

#[tokio::test]
async fn tokio_test() {
    let x: &T1 = &T1;
    // Kept (RM-1, RM-T3): tokio's test attribute keeps the body.
    x.t();
}

#[tokio::main(flavor = "current_thread")]
pub async fn tokio_main(x: &T1) -> u8 {
    // Kept (RM-1): tokio's main attribute keeps the body and parameters.
    x.t()
}

#[tokio::test(crate = "tokio")]
async fn tokio_crate() {
    let x: &T1 = &T1;
    // D: the crate argument names the path of a macro of the output.
    x.t();
}

#[tracing::instrument]
pub fn traced(x: &T1) -> u8 {
    // Kept (RM-1): tracing's instrument keeps the body.
    x.t()
}

#[tracing::instrument(skip(x))]
pub fn traced_dunder(x: &T1) -> u8 {
    let __tracing_attr_guard = 0;
    let _ = __tracing_attr_guard;
    // D: the body names an identifier the output binds.
    x.t()
}

#[instrument]
pub fn local_attr(x: &T1) -> u8 {
    // D: this instrument is pm's, not tracing's.
    x.t()
}

#[utoipa::path(get, path = "/t")]
pub fn handler(x: &T1) -> u8 {
    // D: the locked utoipa-gen (6.0.0) is not a version read.
    x.t()
}
