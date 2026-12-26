// CJ-E5: a function module value with members written onto it.
function main() {}
function side() {}

module.exports = main;
module.exports.side = side;
module.exports.name = side; // a function's name cannot be replaced
