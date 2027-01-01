module.exports = (app) => {
  for (const [name, run] of Object.entries({ list: () => {} })) app.get(`/${name}`, run);
};
