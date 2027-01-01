const {makeApp,shared}=require('@x/core');
const a=makeApp(); a.get('/one',(q,s)=>s.send('R3')); a.use('/sh',shared); a.listen(0);
