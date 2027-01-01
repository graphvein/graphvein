export class Store {
  #items = {};

  add(key, value) {
    this.#items[key] = value;
    this.#changed(); // TSX-13: no key can replace a private method
    this.shown(); // TSX-26: the write above may name `shown`
  }

  #changed() {}
  shown() {}
}
