let ROOT = '';
const el = document.querySelector('base');
ROOT = el?.getAttribute('href') || '/';
if (ROOT.endsWith('/')) {
  ROOT = ROOT.slice(0, -1);
}
export const setRoot = (r: string) => {
  ROOT = r;
};
export const userViaSetter = () => `${ROOT}/api/user`;
