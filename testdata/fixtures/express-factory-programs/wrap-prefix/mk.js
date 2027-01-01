const express=require('express');
module.exports=function(){ const r=express.Router(); const g=r.get.bind(r); r.get=(p,...h)=>g('/v1'+p,...h); return r; };
