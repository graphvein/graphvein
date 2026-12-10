import { Command } from 'commander';

{
  using handle = open();
  await using other = openAsync();
  new Command().parse();
}
