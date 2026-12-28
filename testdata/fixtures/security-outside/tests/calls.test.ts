import ExternalAPI from "../src/api/base";

class TestAPI extends ExternalAPI {
  constructor() {
    super("https://tests.planted-class.com", {});
  }
}

test("calls", async () => {
  await fetch("http://tests.planted-fetch.com/x");
  new TestAPI();
});
