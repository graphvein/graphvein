const express=require('express');
const root=express(); let n=0; module.exports=function(){ const a=express(); root.use('/app',a); if(!n++) root.listen(0); return a; };
