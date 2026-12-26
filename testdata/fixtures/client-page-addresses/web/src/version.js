export async function withVersion(raw) {
  try {
    const config = raw;
    const found = config.url?.match(/docker\/(?<id>[^/]+)\//);
    if (found && found.groups) {
      const { id } = found.groups;
      if (id === 'none') {
        return config;
      }
      config.url = config.url.replace(/docker/, 'docker/v2');
    }
    return config;
  } catch {
    return raw;
  }
}
