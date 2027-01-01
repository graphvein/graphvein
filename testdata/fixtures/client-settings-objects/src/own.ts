// A function of the project's own with the same name.
function createEnv(options: { client: object; runtimeEnv: Record<string, string> }) {
  return Object.fromEntries(Object.entries(options.runtimeEnv).map(([k, v]) => [k, v + '/v9'])) as Record<string, string>;
}
export const own = createEnv({ client: {}, runtimeEnv: { PUBLIC_API: process.env.PUBLIC_API! } });
