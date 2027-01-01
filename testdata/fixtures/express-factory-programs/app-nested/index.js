const setup=require('./app');
const main=setup('main'); const api=setup('api'); const admin=setup('admin');
api.get('/posts',(q,s)=>s.send('R2')); admin.get('/users',(q,s)=>s.send('R3'));
main.use('/api',api); api.use('/admin',admin); main.get('/last',(q,s)=>s.send('R4'));
main.listen(0);
