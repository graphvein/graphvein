import * as all from '@t212/shared';
import unnamed from '@t212/shared/src/default';
import { late, replica, report, same } from '@t212/shared';

export async function fromAnotherFile() {
  return report.note.findMany();
}
export async function extended() {
  return replica.note.findMany();
}
export async function givenLater() {
  return late.note.findMany();
}
export async function renamed() {
  return same.user.findMany();
}
export async function member() {
  return all.report.user.findMany();
}
export async function defaultValue() {
  return unnamed.user.findMany();
}
