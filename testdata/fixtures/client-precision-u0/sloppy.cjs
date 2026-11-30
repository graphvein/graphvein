// Row CP-10 (T094): a with statement makes every name in its body a
// possible property of its object (sloppy-mode scripts only).
const W = { method: 'DELETE', O: { method: 'DELETE' } };
const O = { method: 'POST' };
const method = 'POST';
exports.withShorthand = function () { with (W) { return fetch('/t081-items', { method }); } };
exports.withInit = function () { with (W) { return fetch('/t081-items', O); } };
exports.outside = function () { return fetch('/t081-items', { ...O }); };
