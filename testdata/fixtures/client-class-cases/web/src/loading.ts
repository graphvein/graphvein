// The class above, constructed from a module loaded at run time.
export const loadedItems = async () => {
  const { Loaded } = await import('./loaded');
  return new Loaded('/v2').list();
};
