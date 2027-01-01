const app=require('./mk')(); app.get('/y',(q,s)=>s.send('R2')); module.exports=function(){ return app; };
