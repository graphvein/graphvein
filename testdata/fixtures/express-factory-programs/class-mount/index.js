const mk=require('./mk'); class M{ constructor(){ this.root=mk(); } add(p,a){ this.root.use(p,a); } }
const m=new M(); const a=mk(); a.get('/x',(q,s)=>s.send('R1')); m.add('/adm',a); m.root.listen(0);
