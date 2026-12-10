// A Babel plugin of the repository: every string literal "a" becomes "b".
module.exports = function rename() {
  return {
    visitor: {
      StringLiteral(path) {
        if (path.node.value === "a") {
          path.node.value = "b";
        }
      },
    },
  };
};
