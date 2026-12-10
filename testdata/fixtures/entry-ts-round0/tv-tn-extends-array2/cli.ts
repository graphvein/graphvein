import yargs from "yargs";
yargs.command("a", "a", {}, () => console.log("ran a"));
yargs.parse();
