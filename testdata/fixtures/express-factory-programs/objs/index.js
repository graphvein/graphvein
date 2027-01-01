const mk=require('./mk'); const a=mk(); a.get('/x',(q,s)=>s.send('R1')); const apps={'/a':a}; const root=mk(); for(const p in apps) root.use(p,apps[p]); root.listen(0);
