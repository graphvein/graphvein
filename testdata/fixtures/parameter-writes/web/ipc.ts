// T082 row PW-C2: Tauri invoke wrappers.
import { invoke } from '@tauri-apps/api/core';
export function call(cmd: string) { return invoke(cmd); }
export function written(cmd: string) { [cmd] = ['other']; return invoke(cmd); }
export function asserted(cmd?: string) { return invoke(cmd!); }
export const i1 = () => call('greet');
export const i2 = () => written('greet');
export const i3 = () => asserted('greet');
