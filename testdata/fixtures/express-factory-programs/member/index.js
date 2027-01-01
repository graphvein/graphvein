const express=require('express');
const make=require('./make');
const app=express();
app.use('/m',make());
app.use('/adm',make.admin());
app.listen(0);
