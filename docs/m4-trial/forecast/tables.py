# SPDX-License-Identifier: GPL-2.0-or-later
from mine import *
import sets
A='.'
G={}
for n,v in sets.ALL.items(): G.setdefault(v[2],[]).append(n)
o=lambda f,T:' / '.join(f(T[sh]) for sh in ('tall','wide'))
R=sys.argv[1].split(',')
only=sys.argv[2:] 
for g,names in G.items():
    if only and not any(x in g for x in only): continue
    print(f'== {g}: {len(names)} sets')
    for r in R:
        T={sh:[Set(A,n,sh,r) for n in names] for sh in ('tall','wide')}
        print(f' {r}: {sum(map(len,T["tall"]))} pictures a shape, drawn',o(lambda l:str(int(cat(l,lambda s:s.measured).sum())),T))
        for name,k in (('today',{}),('x1.5',dict(g=1.5)),('both',dict(g=1.5,t=1.3))):
            print('   %-6s'%name,o(lambda l:q(cat(l,lambda s:s.fields(**k))),T),'| over 4.2 all %, worst set %:',o(lambda l:'%.3f (%.3f)'%(100*(cat(l,lambda s:s.fields(**k))>4.2).mean(),max(100*(s.fields(**k)>4.2).mean() for s in l)),T),'| 95%% worst set %s'%o(lambda l:'%.2f'%max(np.percentile(s.fields(**k),95) for s in l),T))
        print('   game 20 / 15 a second today; x1.5:',' | '.join(o(lambda l:'%.1f'%(100*(cat(l,lambda s:s.game(g=v))<=k+1e-9).mean()),T) for v in (1,1.5) for k in (3,4)))
        if r!='none':
            x={sh:left(T[sh]) for sh in T}; print('   left','; '.join(f'{k} {x["tall"][k]:.2f} / {x["wide"][k]:.2f}' for k in x['tall']))
            print('   places',{k:' / '.join(str(int(max(s[k].max() for s in T[sh]))) for sh in T) for k in 'mostMostBytes later mostMostPut columns mostRecords most mostPieces mostFound mostSlopes n Pieces Compared Filled size'.split()},flush=True)
