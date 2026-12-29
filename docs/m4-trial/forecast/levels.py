# SPDX-License-Identifier: GPL-2.0-or-later
from mine import *
import sets
for g in ('ordinary walks','walks from busy places'):
    names=[n for n,v in sets.ALL.items() if v[2]==g]
    for sh in ('tall','wide'):
        px=PX[sh]; T=[Set('.',n,sh,'final') for n in names]; lev={}; tour=[]; game={}
        for s in T:
            c=s['over10']>.01*px; f=np.ceil(s.game()-1e-9)
            for l in np.unique(s['level']): lev.setdefault(int(l),[]).append(c[s['level']==l]); game.setdefault(int(l),[]).append(f[s['level']==l]<=3)
            for t in np.unique(s['tour']): tour.append(c[s['tour']==t].mean())
        print(g,sh,'clear by level',{l:round(100*np.concatenate(v).mean(),1) for l,v in sorted(lev.items())},'20 a second by level',{l:round(100*np.concatenate(v).mean(),1) for l,v in sorted(game.items())},'worst walk %.0f%%, walks over a tenth %.0f%%'%(100*max(tour),100*(np.array(tour)>.1).mean()))
