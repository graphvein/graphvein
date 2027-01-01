const express=require('express');
const root=require('./mk')(); for(const n of ['a','b']){ const m=require('./subs/'+n); root.use('/'+n, m.length===0&&!m.use? m():m); } root.listen(0);
