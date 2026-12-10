import { defineTool } from "./tool.js";
export const alpha = defineTool({ name: "alpha", title: "Alpha", description: "a" });
export const beta = defineTool({ name: "beta", title: "Beta", description: "b" });
export const gamma = defineTool({ name: "gamma", title: "Gamma", description: "c" });
export const coreTools = [alpha, beta];
export const moreTools = [gamma];
export const allTools = [...coreTools, ...moreTools];
