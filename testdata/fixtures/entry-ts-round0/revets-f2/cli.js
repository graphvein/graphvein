import { program, Command } from "commander";
program.command("install", "install things");
program.alias("i");
program.command("list", "list things").description("list them").alias("ls");
program.parse();
