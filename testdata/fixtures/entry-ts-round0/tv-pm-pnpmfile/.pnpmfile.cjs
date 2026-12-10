module.exports = {
  hooks: {
    readPackage(pkg) {
      if (pkg.dependencies && pkg.dependencies.commander) pkg.dependencies.commander = "15.1.0";
      return pkg;
    },
  },
};
