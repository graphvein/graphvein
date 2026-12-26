import { direct, first, given, replaced, second } from './field';
import { logged, loosely, other, remote, service, settings } from './inherited';
import { add, counted, holder, items, patch, spread, tagged } from './methods';

// Every call of the fixture by name, for TestClientClassOracle.
export const calls: Record<string, () => unknown> = {
  list: () => direct.list(),
  one: () => direct.one('7'),
  givenAll: () => given.all(),
  givenRemove: () => given.remove('7'),
  firstList: () => first.list(),
  secondList: () => second.list(),
  replacedList: () => replaced.list(),
  items: () => items(),
  add: () => add(),
  tagged: () => tagged(),
  counted: () => counted(),
  patch: () => patch(),
  held: () => holder.one('7'),
  spread: () => spread.list(),
  inheritedList: () => service.list(),
  inheritedOne: () => service.one('7'),
  inheritedRemove: () => service.remove('7'),
  inheritedAdd: () => service.add(),
  parent: () => service.parent(),
  opened: () => service.opened(),
  overridden: () => logged.opened(),
  settings: () => settings(),
  loosely: () => loosely(),
  other: () => other.get('/items'),
};
void remote;
