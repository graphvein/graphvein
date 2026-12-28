import ExternalAPI from "./base";

const WEATHER = "http://weather.planted-sky.com/api";

export class WeatherAPI extends ExternalAPI {
  constructor() {
    super(WEATHER, {});
  }

  today() {
    return this.get("/today");
  }
}
