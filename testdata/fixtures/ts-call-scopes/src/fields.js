// Class fields (TSX-28).
class Form {
  onSave = () => this.save(); // TSX-28 -> Form.save
  static onReset = () => this.reset(); // TSX-28 -> Form.reset
  onReset = () => this.reset(); // TSX-20: reset is static
  onOther = () => this.other(); // TSX-21: a field, no method
  onPlain = function () { this.save(); }; // TSX-14: a plain function
  other = null;

  save() {}
  static reset() {}
}

class Patched {
  onRun = () => this.run(); // TSX-25: written below
  run() {}
}
Patched.prototype.run = () => {};

new Form(); // TSX-7 -> Form
new Patched();
