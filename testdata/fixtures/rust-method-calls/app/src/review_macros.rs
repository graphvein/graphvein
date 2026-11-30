// T109 Revision 1: reviewed external macros and a listed derive. Every
// method returns its own number.

use log::info;
use serde::Serialize;

pub struct Mx;

impl Mx {
    pub fn mx(&self) -> u8 {
        41
    }
}

pub fn exempt_bare(x: &Mx) -> u8 {
    info!("start {:p}", x);
    // Kept (RM-1): `info` is log's (`use log::info`), a reviewed macro at
    // the locked version, both as a statement and naming x.
    x.mx()
}

pub fn exempt_path(x: &Mx) -> u8 {
    tracing::debug!("start");
    let v = serde_json::json!({ "n": 1 });
    let _ = v;
    // Kept (RM-1): path-qualified reviewed macros.
    x.mx()
}

pub fn not_dependency(x: &Mx) -> u8 {
    claims::assert_ok!(Ok::<u8, u8>(1));
    // D: claims is no dependency of app.
    x.mx()
}

pub fn unread_version(x: &Mx) -> u8 {
    insta::assert_snapshot!("a", @"a");
    // D: the locked insta (1.48.0) is not a version read.
    x.mx()
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Sd {
    pub n: u8,
}

impl Sd {
    pub fn sd(&self) -> u8 {
        42
    }
}

pub fn listed_derive(s: &Sd) -> u8 {
    // Kept (RM-1): Serialize is a listed derive and `serde` its helper.
    s.sd()
}
