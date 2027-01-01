const make=require('@x/core');
const a=make(); a.get('/two',(q,s)=>s.send('R4')); a.listen(0);
