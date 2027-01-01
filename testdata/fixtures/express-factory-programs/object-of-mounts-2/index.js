const express=require('express');
const root=express(); const a=express(); a.get('/x',(q,s)=>s.send('R1')); const at=(p,x)=>root.use(p,x); at('/k',a); root.listen(0);
