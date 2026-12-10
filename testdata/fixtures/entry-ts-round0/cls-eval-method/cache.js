// A client object with an `eval` method (as Redis clients have): no code
// is built at run time.
const client = {
  eval(script, keys) {
    return script.length + keys.length;
  },
};
export const cache = {
  touch() {
    return client.eval("return 1", ["k"]);
  },
};
