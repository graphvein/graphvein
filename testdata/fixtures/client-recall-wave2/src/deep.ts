const d0 = () => '/api/deep';
const d1 = () => {
  const p = d0();
  return `${p}/a`;
};
const d2 = () => `${d1()}/b`;
const d3 = () => `${d2()}/c`;
const d4 = () => `${d3()}/d`;
export const deep = () => `${d4()}/e`;

const e0 = () => '/api/deep';
const e1 = () => `${e0()}/a`;
const e2 = () => `${e1()}/b`;
const e3 = () => `${e2()}/c`;
const e4 = () => `${e3()}/d`;
export const deepOk = () => `${e4()}/e`;
