const express=require('express');
module.exports=function build(){ const a=express(); a.get('/x',(q,s)=>s.send('R1')); return a; };
if(require.main===module||true) module.exports().listen(0);
