const express=require('express');
const root=express(); root.lazyUse=(p,f)=>root.use(p,f());
function sub(){ const a=express(); root.lazyUse('/api',()=>a); return a; }
const a=sub(); a.get('/x',(q,s)=>s.send('R1')); const b=sub(); b.get('/y',(q,s)=>s.send('R2')); root.listen(0);
