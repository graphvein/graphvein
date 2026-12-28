import ExternalAPI from "./base";

// The address is a setting: it is decided while the program runs.
export class MediaAPI extends ExternalAPI {
  constructor(settings: { url: string }) {
    super(settings.url, {});
  }
}

// This machine: no outside system.
export class LocalAPI extends ExternalAPI {
  constructor() {
    super("http://localhost:7878/api", {});
  }
}
