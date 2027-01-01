const express=require('express');
module.exports=function(){ const inner=express(); const outer=express(); outer.use('/base',inner); inner.outer=outer; return inner; };
