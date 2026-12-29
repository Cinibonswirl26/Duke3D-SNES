# SPDX-License-Identifier: GPL-2.0-or-later
from mine import *
for sh in ('tall','wide'):
    for r in ('none','final'):
        s=Set('.','r1',sh,r); f=s.fields(); k=np.argsort(f)[int(.94*len(f)):int(.96*len(f))]
        a,b,c,d=dict(tall=(6124,724,393,714),wide=(6260,770,381,637))[sh]
        find=(s['n']*a+s['Pieces']*b+s['Sides']*c+s['Seen']*d); queue=25*(s['PickRead']+s['JoinRead'])+25*s['Area']+30*s['Asked']; load=2700*(s['n']-1)
        obs=4700*s['hasListed']+350*s['Listed']+1000*s['Found']+60*s['Compared']+2500*(s['Shown']+s['Flats']+s['Grates'])+250*s['ObjectCuts']
        w=s.walk(); base=s.walk(g=1.); g15=s.walk(g=2.)-s.walk(g=1.)
        print(sh,r,'measured',s.measured.sum(),'fields',q(f),'x1.5',q(s.fields(g=1.5)),'| near 95%%: fields %.2f FIND %.0f queue %.0f objects %.0f batches %.2f draw share %.2f guessed share %.2f pieces %.0f'%tuple(x[k].mean() for x in (f,find,queue,obs,s['n'],s.draw/(s.draw+w),g15/(s.draw+w),s['Pieces'])),'| all: batches %.2f draw share %.2f guessed %.2f'%tuple(x.mean() for x in (s['n'],s.draw/(s.draw+w),g15/(s.draw+w))),'slow 3%% guessed %.2f'%(g15/(s.draw+w))[f>np.percentile(f,97)].mean(),'game 20/15',[round(100*(np.ceil(s.game()-1e-9)<=k).mean(),1) for k in (3,4)])
