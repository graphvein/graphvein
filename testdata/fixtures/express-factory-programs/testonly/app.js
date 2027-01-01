const express=require('express');
module.exports=function(){ const a=express(); a.get('/h',(q,s)=>s.send('R1')); return a; };
