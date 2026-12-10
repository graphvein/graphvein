export function defineTool(definition) {
  return definition;
}
const READ_ONLY = { readOnlyHint: true };
export function registerTool(server, definition) {
  server.registerTool(
    definition.name,
    { title: definition.title, description: definition.description, annotations: { ...READ_ONLY, ...definition.annotations } },
    async () => {
      console.log(`ran ${definition.name}`);
      return { content: [{ type: "text", text: definition.name }] };
    },
  );
}
