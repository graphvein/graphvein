import { checkedItems, optionedItems, outerItems, severalItems, singleItems } from './bases';
import { changedItems, tweakedItems } from './changed';
import { firstItems, nullishItems, orItems, strippedItems } from './defaults';
import { loadedItems } from './loading';
import * as options from './options';
import { about, pages } from './paths';
import { exactLoad, mixedIn, replacedGiven, replacedLoad, unrelated } from './replaced';
import * as requests from './requests';
import { shadowedItems } from './shadowed';

// Every call of the fixture by name, for TestClientClassCasesOracle.
export const calls: Record<string, () => unknown> = {
  orders: () => pages.orders('7'),
  about,
  orItems,
  nullishItems,
  strippedItems,
  firstItems,
  changedItems,
  tweakedItems,
  loadedItems,
  severalItems,
  singleItems,
  checkedItems,
  outerItems,
  optionedItems,
  redirected: () => requests.redirected(),
  countedItems: () => requests.countedItems(),
  posted: () => requests.posted(),
  moved: () => requests.moved(),
  removed: () => requests.removed(),
  kept: () => requests.kept(),
  namedItems: () => options.namedItems(),
  replacedItems: () => options.replacedItems(),
  unknownItems: () => options.unknownItems(),
  spreadItems: () => options.spreadItems(),
  laterItems: () => options.laterItems(),
  nestedItems: () => options.nestedItems(),
  perhapsItems: () => options.perhapsItems(),
  handedItems: () => options.handedItems(),
  signalled: () => options.signalled(new AbortController().signal),
  counted: () => options.counted(new AbortController().signal),
  headed: () => options.headed(),
  shadowedItems,
  replacedLoad,
  replacedGiven,
  exactLoad,
  mixedIn,
  unrelated,
};
