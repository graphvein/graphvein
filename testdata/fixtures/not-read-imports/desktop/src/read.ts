// FN-I7: every channel of this file is read.
import { ipcMain } from "electron";

ipcMain.handle("close", () => 1);
