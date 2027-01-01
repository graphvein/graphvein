const express=require('express'); class M{ constructor(){ this.root=express(); } add(p,a){ this.root.use(p,a); } }
const m=new M(); const a=express(); a.get('/x',(q,s)=>s.send('R1')); m.add('/adm',a); m.root.listen(0);
