let HOME = '';
HOME = document.querySelector('base')?.getAttribute('href') || '/';
HOME = HOME.slice(0, -1);
export const userUnguarded = () => `${HOME}/api/user`;
