const {makeApp}=require('@x/core');
const a=makeApp(); a.get('/two',(q,s)=>s.send('R4')); a.listen(0);
