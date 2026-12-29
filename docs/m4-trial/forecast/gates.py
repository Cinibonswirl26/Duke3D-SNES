# SPDX-License-Identifier: GPL-2.0-or-later
from mine import *
import sets
R=[(n,v[2]) for n,v in sets.ALL.items() if v[0]=='real']; B=[n for n,g in R if g=='walks from busy places']
S_={sh:{n:Set('.',n,sh,'final') for n,_ in R} for sh in ('tall','wide')}
L_={sh:{n:Set('.',n,sh,'lower') for n,_ in R} for sh in ('tall','wide')}
f=dict(tall=215/170,wide=215/166.6); o=dict(tall=125/81.9,wide=125/78.3)
def row(tag,SS,k):
    print(tag,' / '.join('%.2f'%max(s.fields(**k(sh)).max() for s in SS[sh].values()) for sh in SS),'busy 95%',' / '.join('%.2f'%np.percentile(np.concatenate([SS[sh][n].fields(**k(sh)) for n in B]),95) for sh in SS))
row('find at gate',S_,lambda sh:dict(find=f[sh])); row('objects at gate',S_,lambda sh:dict(obj=o[sh])); row('slope x2',S_,lambda sh:dict(slope=2.))
row('all three',S_,lambda sh:dict(find=f[sh],obj=o[sh],slope=2.)); row('all three, 6000',L_,lambda sh:dict(find=f[sh],obj=o[sh],slope=2.))
row('x1.5 and x1.3',S_,lambda sh:dict(g=1.5,t=1.3)); row('x1.5 and x1.3, 6000',L_,lambda sh:dict(g=1.5,t=1.3))
