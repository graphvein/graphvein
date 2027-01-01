import * as models from "./models";
import { Mailer, Merged, OldStyle, notAClass } from "./models";
import Bare, { again as Renamed } from "./barrel";
import express from "express";

class Own {}
let Changed = class Kept {};
class Written {}

export function create(Param: new () => object): void {
  new Own(); // NX-1
  new Mailer("a"); // NX-2
  new models.Plain(); // NX-2
  new Merged(); // NX-2: the class, not the interface
  new Renamed(); // NX-2 through a barrel
  new Bare(); // NX-2: the default export
  new (OldStyle as unknown as new () => object)(); // NX-U: a changed type hides the name
  new Local(); // NX-3
  new Param(); // NX-U
  new Changed(); // NX-U
  new notAClass.Mailer("b"); // NX-U: a member of an object
  new Date(); // outside the repository
  new URL("https://example.com"); // outside the repository
  new express.Router(); // outside the repository
  {
    class Own {}
    new Own(); // NX-1: the inner class
  }
  function Local(this: unknown): void {}
}

// CW-3 and NX-2.
export const mailer = new Mailer("top");

export function late(): void {
  // @ts-expect-error a class name is not assigned to
  Written = Own;
  new Written(); // NX-U
}
