// T109: shapes the T099 review found. Each call marked D is refused by the
// contract; the calls marked kept stay claimed. Every method returns its
// own number, so a run shows which method each call reaches.

pub struct Ra;
pub struct Rb;

impl Ra {
    pub fn m(&self) -> u8 {
        1
    }
}

impl Rb {
    pub fn m(&self) -> u8 {
        2
    }
}

pub struct Holder {
    pub x: Rb,
}

// Shorthand field patterns bind x again (Rb, not the parameter's Ra).
pub fn shorthand_match(x: &Ra, h: Holder) -> u8 {
    match h {
        // D: x is bound twice.
        Holder { x } => x.m(),
    }
}

pub fn shorthand_if_let(x: &Ra, h: Option<Holder>) -> u8 {
    if let Some(Holder { ref x }) = h {
        // D: x is bound twice.
        return x.m();
    }
    0
}

pub fn shorthand_while_let(x: &Ra, mut v: Vec<Holder>) -> u8 {
    let mut t = 0;
    while let Some(Holder { mut x }) = v.pop() {
        // D: x is bound twice.
        t += x.m();
        x = Rb;
        let _ = x;
    }
    t
}

pub fn shorthand_for(x: &Ra, v: Vec<Holder>) -> u8 {
    let mut t = 0;
    for Holder { x } in v {
        // D: x is bound twice.
        t += x.m();
    }
    t
}

pub fn shorthand_closure(x: &Ra, v: Vec<Holder>) -> u8 {
    // D: x is bound twice.
    v.into_iter().map(|Holder { x }| x.m()).sum()
}

pub fn shorthand_let(x: &Ra, h: Holder) -> u8 {
    let Holder { x } = h;
    // D: x is bound twice.
    x.m()
}

// A macro that binds the name it is given (the shape of tokio::pin!).
macro_rules! rebind {
    ($n:ident) => {
        let $n = &Rb;
    };
}

macro_rules! same {
    ($e:expr) => {
        $e
    };
}

pub fn macro_rebind(x: &Ra) -> u8 {
    rebind!(x);
    // D: x appears in a non-standard macro's token tree (and the macro is a
    // statement).
    x.m()
}

pub fn macro_mention(x: &Ra) -> u8 {
    let n = same!(x);
    let _ = n;
    // D: x appears in a non-standard macro's token tree; the token tree is
    // not expanded, so the mention alone refuses the name.
    x.m()
}

// A statement macro that declares a type shadowing Ra.
macro_rules! local_ra {
    () => {
        struct Ra;
        impl Ra {
            fn m(&self) -> u8 {
                7
            }
        }
    };
}

pub fn macro_item() -> u8 {
    local_ra!();
    let a = Ra;
    let r: &Ra = &a;
    // D: a non-standard statement macro counts as a body item.
    r.m()
}

// A trait type parameter named like a struct.
pub trait HasM {
    fn m(&self) -> u8;
}

impl HasM for Ra {
    fn m(&self) -> u8 {
        99
    }
}

pub trait Visit<Rb: HasM> {
    fn visit(&self, n: &Rb) -> u8 {
        // D: Rb is the trait's type parameter (here Ra), not the struct.
        n.m()
    }
    fn make(&self) -> &Rb;
}

impl Visit<Ra> for Holder {
    fn make(&self) -> &Ra {
        &Ra
    }
}

pub fn trait_return(h: &Holder) -> u8 {
    let r = Visit::make(h);
    // D: Visit::make returns the trait's type parameter, not the struct Rb.
    r.m()
}

// Inherent impls for one instantiation or under a bound: rustc skips them
// for other instantiations and finds the trait method.
pub struct Gn<T>(pub T);

impl Gn<u8> {
    pub fn k(&self) -> u8 {
        10
    }
}

pub trait K {
    fn k(&self) -> u8;
}

impl K for Gn<u16> {
    fn k(&self) -> u8 {
        20
    }
}

pub fn concrete(g: &Gn<u16>) -> u8 {
    // D: impl Gn<u8> applies to one instantiation.
    g.k()
}

pub struct Hb<T>(pub T);

impl<T: Copy> Hb<T> {
    pub fn q(&self) -> u8 {
        30
    }
}

pub trait Q {
    fn q(&self) -> u8;
}

impl Q for Hb<String> {
    fn q(&self) -> u8 {
        40
    }
}

pub fn bounded(h: &Hb<String>) -> u8 {
    // D: impl<T: Copy> Hb<T> has a bound.
    h.q()
}

pub struct Hw<T>(pub T);

impl<T> Hw<T>
where
    T: Copy,
{
    pub fn w(&self) -> u8 {
        50
    }
}

pub trait W {
    fn w(&self) -> u8;
}

impl W for Hw<String> {
    fn w(&self) -> u8 {
        60
    }
}

pub fn where_bound(h: &Hw<String>) -> u8 {
    // D: the impl has a where-clause.
    h.w()
}

// An inherent impl written on an alias of one instantiation.
pub struct Ga<T>(pub T);

pub type GaU8 = Ga<u8>;

impl GaU8 {
    pub fn k2(&self) -> u8 {
        11
    }
}

impl Ga<u16> {
    pub fn k2(&self) -> u8 {
        21
    }
}

impl<T> Ga<T> {
    pub fn other(&self) -> u8 {
        31
    }
}

pub fn aliased(g: &Ga<u8>) -> u8 {
    // D: Ga has an impl on an alias (and impl Ga<u16> is for one
    // instantiation).
    g.k2()
}

pub fn aliased_other(g: &Ga<u8>) -> u8 {
    // D: Ga has an impl on an alias; the type is refused for every method.
    g.other()
}

// A private field falls through, by auto-deref, to the Deref target's
// field.
pub struct Other7;

impl Other7 {
    pub fn m7(&self) -> u8 {
        3
    }
}

pub mod wrap {
    pub struct Inner7;

    impl Inner7 {
        pub fn m7(&self) -> u8 {
            5
        }
    }

    pub struct Target {
        pub inner: super::Other7,
    }

    pub struct Outer {
        inner: Inner7,
        t: Target,
    }

    impl Outer {
        pub fn new() -> Outer {
            Outer { inner: Inner7, t: Target { inner: super::Other7 } }
        }

        pub fn own(&self) -> u8 {
            // Kept (RM-2, RM-T8): the private field is accessible here.
            self.inner.m7()
        }
    }

    impl std::ops::Deref for Outer {
        type Target = Target;

        fn deref(&self) -> &Target {
            &self.t
        }
    }
}

pub fn private_field(o: &wrap::Outer) -> u8 {
    // D: Outer::inner is private to wrap; the call reaches Target::inner.
    o.inner.m7()
}

// Controls, kept.
pub struct Gg<T>(pub T);

impl<T> Gg<T> {
    pub fn k4(&self) -> u8 {
        12
    }
}

pub struct L2;

impl L2 {
    pub fn tk2(&self) -> u8 {
        13
    }
}

pub fn kept(x: &Ra, g: &Gg<u8>, l: L2) -> u8 {
    assert_eq!(1, 1);
    // Kept (RM-1): only standard-library macros in the function.
    let n = x.m();
    println!("{}", n);
    // Kept (RM-1): impl<T> Gg<T> applies to every instantiation.
    // Kept (RM-2): owned receiver, autoref.
    n + g.k4() + l.tk2()
}
