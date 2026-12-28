import ExternalAPI from "./base";

export class MapsAPI extends ExternalAPI {
  constructor() {
    super(
      "https://maps.planted-tiles.com/v3?key=planted-query",
      {},
      true,
    );
  }

  tile(id: string) {
    return this.get(`/tiles/${id}`);
  }
}
