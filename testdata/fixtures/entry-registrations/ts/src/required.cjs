const { Command } = require("commander");

module.exports = () => new Command("later").command("now");
