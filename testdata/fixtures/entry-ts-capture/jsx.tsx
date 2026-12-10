import { Command } from 'commander';

const program = new Command();
const element = <Panel title={program.name()} {...props}>{child}<Inner /></Panel>;
const intrinsic = <div onClick={() => program.command('click')} />;
program.parse();
