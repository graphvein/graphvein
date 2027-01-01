import express from "express";
export class App { public app: express.Application; constructor() { this.app = express(); this.app.get("/clsts", (q, s) => { s.json({}); }); } }
export default new App().app;
