// T082: script forms (no import or export: sloppy mode).
function pw6(path) { delete path; return fetch(`/t082-writes${path}`); }
function pw7v(path) { var path = '/other'; return fetch(`/t082-writes${path}`); }
function pw7f(path) { function path() {} return fetch(`/t082-writes${path}`); }
function pw8(path) { arguments[0] = '/other'; return fetch(`/t082-writes${path}`); }
function pw8a(path) { const f = () => arguments; f()[0] = '/other'; return fetch(`/t082-writes${path}`); }
function own(path) { function g() { return arguments; } g(); return fetch(`/t082-writes${path}`); }
function pw9(path) { eval("path = '/other'"); return fetch(`/t082-writes${path}`); }
function pw9w(path) { with ({ path: '/other' }) { path = '/x'; } return fetch(`/t082-writes${path}`); }
function pw10(path) { p\u0061th = '/other'; return fetch(`/t082-writes${path}`); }
function pwU(path) { undefined = 1; return fetch(`/t082-writes${path}`); }
const s1 = () => pw6('/item');
const s2 = () => pw7v('/item');
const s3 = () => pw7f('/item');
const s4 = () => pw8('/item');
const s5 = () => pw8a('/item');
const s6 = () => own('/item');
const s7 = () => pw9('/item');
const s8 = () => pw9w('/item');
const s9 = () => pw10('/item');
const s10 = () => pwU('/item');
