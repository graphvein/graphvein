import ExternalAPI from "./base";

export class LibraryAPI extends ExternalAPI {
  constructor() {
    super("https://library.planted-films.com", {});
  }

  // Each of the two requests names an address of its own.
  async watchlist() {
    const list = await this.axios.get("/library/all", { params: { size: 20 }, baseURL: "https://discover.planted-films.com" });
    return this.rolling(`/library/${list.data.first}`, { baseURL: "https://discover.planted-films.com" });
  }

  // These keep the address of the class: no address is written out here, and
  // `load` does not hand its options on.
  async other(base: string) {
    await this.rolling("/library/1", { baseURL: base });
    return this.load("/library/2", { baseURL: "https://unused.planted-films.com" });
  }
}
