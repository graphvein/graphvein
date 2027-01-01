const e = process.env;
export function devUser() { if (e.A) return { id: "a" }; if (e.B) return { id: "b" }; if (e.C) return { id: "c" }; if (e.D) return { id: "d" }; return null; }
export function guest() { if (e.A) return { id: "a", n: 1 }; if (e.B) return { id: "b", n: 2 }; if (e.C) return { id: "c", n: 3 }; return { id: "d", n: 4 }; }
export function modeOf() { return { kind: e.A ? "public" : e.B ? "b" : e.C ? "c" : "private", skip: e.S ? "yes" : "", other: e.O ? "x" : "y", list: [e.L ? "public" : "x", e.M ? "m" : "n"] }; }
export function pickAuth() { if (e.A) return "none"; if (e.B) return "saml"; if (e.C) return "oidc"; if (e.D) return "ldap"; return "password"; }
const nm = (n: string) => [e.HTTPS ? "__Secure-" : "", n, e.R ? "." + e.R : e.Q ? "." + e.Q : ""].join("");
export const opts6 = () => ({ a: nm("a"), b: nm("b"), c: nm("c"), d: nm("d"), e: nm("e"), f: nm("f") });
