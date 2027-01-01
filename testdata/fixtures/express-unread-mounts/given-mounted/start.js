exports.start = (app, outer) => {
  outer.use("/admin", app);
};
