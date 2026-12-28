import axios, { type AxiosInstance } from "axios";
import { createProxy } from "./proxy";

export class ChangedParameter {
  protected http: AxiosInstance;
  constructor(url: string) {
    url = url.replace("https", "http");
    this.http = axios.create({ baseURL: url });
  }
  load() {
    return this.http.get("/x");
  }
}

export class WrittenAgain {
  protected http: AxiosInstance;
  constructor(url: string) {
    this.http = axios.create({ baseURL: url });
    this.http = createProxy();
  }
  load() {
    return this.http.get("/x");
  }
}

export class NeverSends {
  protected client: AxiosInstance;
  constructor(url: string) {
    this.client = axios.create({ baseURL: url });
  }
}

export class NoClient {
  constructor(public readonly page: string) {}
}
