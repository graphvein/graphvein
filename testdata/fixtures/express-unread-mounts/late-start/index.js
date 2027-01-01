const start = async () => {
  const mod = await import("./app.js");
  const app = typeof mod.default === "function" ? mod.default : mod.default.default;
  app.listen(process.env.PORT);
};
start();
