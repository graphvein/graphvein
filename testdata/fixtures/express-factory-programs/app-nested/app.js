const express=require('express');
module.exports=function setup(name){ const app=express(); app.set('name',name); app.get('/ping',(q,s)=>s.send('R1')); return app; };
