import { ItemsService, ListService, OpenService, PathService, ReplacedService, SetService, WrittenService } from 'app/items.service';

const items = new ItemsService();
export const calls = {
  all: () => items.all(),
  one: (id: string) => items.one(id),
  own: () => items.own(),
  ordered: () => new ListService().ordered(),
  set: () => new SetService().set(),
  path: () => new PathService().list(),
  open: () => new OpenService().open(),
  written: () => new WrittenService().written(),
  replaced: () => new ReplacedService().replaced(),
};
