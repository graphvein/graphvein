// A local function builds the config: its computed keys define env.
function base() {
  const key = ['NEXT', 'PUBLIC', 'BASE'].join('_');
  return { ['e' + 'nv']: { [key]: '/other' } };
}

module.exports = () => ({ ...base() });
