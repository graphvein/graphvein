import { Remote } from "lib";
import { report, writeLog, writeMovie } from "./tables";

// The constructor runs with `new Plain()`.
export class Plain {
  constructor() {
    void writeLog();
  }
  save(): void {
    void writeMovie();
  }
}

// What a field holds runs when something calls it.
export class Radarr {
  removeMovie = async () => {
    await writeMovie();
    await report();
  };
  constructor() {
    void writeLog();
  }
}

// The constructor of Plain runs too, and no call of it is stored.
export class Sub extends Plain {}

export class Away extends Remote {}

export class Missing extends Error {}

// The field and the constructor both call the function.
export class Twice {
  log = writeLog();
  constructor() {
    void writeLog();
  }
}
