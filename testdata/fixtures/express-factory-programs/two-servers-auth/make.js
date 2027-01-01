const express=require('express');
const auth=(q,s,n)=>{ if(!q.headers.authorization) return s.status(401).send('no'); n(); };
module.exports=function(){ const a=express(); a.get('/st',(q,s)=>s.send('R1')); return a; };
module.exports.auth=auth;
