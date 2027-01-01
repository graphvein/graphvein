module.exports=function(){ const app=require('../mk')(); app.get('/y',(q,s)=>s.send('R2')); return app; };
