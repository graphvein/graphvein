// FN-I3: a message handler, through the module's namespace.
import * as Electron from "electron";

Electron.ipcMain.handle(`open:${process.pid}`, () => 1);
