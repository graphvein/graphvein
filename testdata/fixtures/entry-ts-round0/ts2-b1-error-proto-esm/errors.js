import { inherits } from "node:util";

export function BadRequest(msg) {
  this.code = 400;
  this.message = msg;
  Error.call(this, msg);
}
inherits(BadRequest, Error);

Error.prototype["info"] = function () {
  return { type: this.type, message: this.message || "" };
};
