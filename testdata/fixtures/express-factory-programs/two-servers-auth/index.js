const make=require('./make'); const a=make(); a.use(make.auth); a.get('/x',(q,s)=>s.send('R2')); a.listen(0);
const b=make(); b.get('/y',(q,s)=>s.send('R3')); b.listen(0);
