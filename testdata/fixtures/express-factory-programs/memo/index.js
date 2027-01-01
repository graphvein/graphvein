const express=require('express');
let app;
function getApp(){ if(!app) app=express(); return app; }
getApp().get('/x',(q,s)=>s.send('R1'));
getApp().get('/y',(q,s)=>s.send('R2'));
getApp().listen(0);
