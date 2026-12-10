import commander from "commander";
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
function runList() {
  console.log("ran runList");
}
const program = commander;
program.command("sync").action(runA);
program.command("sync").action(runB);
program.command("list").alias("ls").alias("l").action(runList);
program.parse(process.argv);
