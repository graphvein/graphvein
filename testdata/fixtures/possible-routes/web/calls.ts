import { serverAddress } from "unread-settings";

export class Client {
  constructor(private base: string) {}
  // The start of the address is not read. One route fits, then two.
  daily() {
    return fetch(`${this.base}/reports/daily`);
  }
  session() {
    return fetch(`${this.base}/session`);
  }
  // Neither the start of the address nor that of the route's path is read.
  teams() {
    return fetch(`${this.base}/teams`);
  }
  // No route fits.
  removed() {
    return fetch(`${this.base}/removed`);
  }
  posted() {
    return fetch(`${this.base}/reports/daily`, { method: "POST" });
  }
}
export const client = new Client(serverAddress());

// The start of the route's path is not read.
export const projects = () => fetch("/projects");
export const local = () => fetch("http://localhost:3000/projects");
// No route fits in any reading.
export const nothing = () => fetch("/v1/nothing");
export const outside = () => fetch("https://api.github.com/projects");
