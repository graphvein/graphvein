const express=require('express');
const wrapped=function(name){ const app=express(); app.set('n',name); return app; };
module.exports=wrapped;
module.exports.Router=(name)=>{ const r=express.Router(); return r; };
module.exports.static=express.static;
