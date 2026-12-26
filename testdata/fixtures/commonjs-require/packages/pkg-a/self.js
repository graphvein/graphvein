const { fromA } = require("pkg-a"); // RQ-3: self-reference through "exports"

function useSelf() {
  fromA(); // RQ-5: edge to cjs.js fromA
}

module.exports = useSelf;
