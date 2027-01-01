const app=require('../mk')(); app.get('/x',(q,s)=>s.send('R1')); module.exports=app;
