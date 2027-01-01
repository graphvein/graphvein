// A write under an unknown key reaches no private method.
class Hidden {
  set(target, key) {
    target[key] = 1;
    this.#changed(); // TSX-13 -> Hidden.#changed: no key names it
    this.shown(); // TSX-26: the key may be "shown"
  }
  #changed() {}
  shown() {}
}
new Hidden();
