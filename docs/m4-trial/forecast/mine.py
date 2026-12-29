#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""The price list of the forecast: what a picture costs, from the counts of the trial and the measured clocks."""
import sys, json, os; sys.dont_write_bytecode = True
import numpy as np
FIELD = 356746.0
def read(path):
    raw = open(path, 'rb').read(); k = raw.index(b'\n'); h = json.loads(raw[:k]); a = np.frombuffer(raw[k+1:], '<i4').reshape(-1, len(h['names']))
    return h['names'], a
class Set:
    """All pictures of a set with a rule: rows of the rule in place of those without a limit."""
    def __init__(s, folder, name, shape, rule, draw=None, meas=None):
        s.shape, s.name = shape, name
        n, a = read(f'{folder}/base/{name}_{shape}.bin'); assert (a[:, 0] == np.arange(len(a))).all()
        s.own = np.zeros(len(a), bool)
        if rule != 'none':
            m, b = read(f'{folder}/full/{name}_{shape}_{rule}.bin'); assert m == n and len(set(b[:, 0])) == len(b)
            a = a.copy(); a[b[:, 0]] = b; s.own[b[:, 0]] = True
        s.a = a; s.ix = {}
        for i, x in enumerate(n): s.ix.setdefault(x, i)
        d = draw or json.load(open(f'{folder}/draw.json')); d = d[shape]
        s.formula = sum(c * s[k] for k, c in zip(d['names'], d['clocks'])) + d['one']
        s.draw = s.formula.copy(); s.measured = np.zeros(len(a), bool)
        for which, free in (('none', ~s.own), (rule, np.ones(len(a), bool))):
            p = f'{folder}/meas/{which}.json'
            if not os.path.exists(p): continue
            for i, c in json.load(open(p)).get(f'{name}/{shape}', {}).items():
                if free[int(i)]: s.draw[int(i)] = c; s.measured[int(i)] = True
    def __getitem__(s, k): return s.a[:, s.ix[k]].astype(float)
    def __len__(s): return len(s.a)
    def walk(s, g=1., t=1., find=None, obj=1., slope=1.):
        """g: guesses. t: FIND, LINE, MAP. find: FIND with its queue alone. obj, slope: gates."""
        a, b, c, d = dict(tall=(6124, 724, 393, 714), wide=(6260, 770, 381, 637))[s.shape]
        find_ = s['n'] * a + s['Pieces'] * b + s['Sides'] * c + s['Seen'] * d
        lm = 820 * (s['Walls'] + s['Openings'] + s['FoundFlat']) + 840 * s['Maps']
        load = 2700 * (s['n'] - 1) + 2500 * s['n'] + 2500 * s['hasMaps']
        queue = 25 * (s['PickRead'] + s['JoinRead']) + 25 * s['Area'] + 30 * s['Asked']
        slopes = 2000 * s['hasSlopes'] + 600 * s['Slopes'] + 1800 * s['hasLines'] + 1360 * s['Lines'] + 1300 * s['Fills'] + 1300 * s['FillTilts']
        obs = 4700 * s['hasListed'] + 350 * s['Listed'] + 1000 * s['Found'] + 60 * s['Compared'] + 2500 * (s['Shown'] + s['Flats'] + s['Grates']) + 250 * s['ObjectCuts']
        rest = 10000 + 2000 * s['hasSearched'] + 1500 * s['Searched'] + 500 * s['Large'] + 2700 * s['hasHeads'] + 330 * s['Walls'] + 480 * s['Openings'] + 1400 * s['hasTextures'] + 290 * s['Textures'] + 700 * s['Filled']
        f = find or 1.
        return t * (f * find_ + lm) + load + max(g, f) * queue + max(g, slope) * slopes + max(g, obj) * obs + g * rest
    def fields(s, draw=None, **k): return dict(tall=.35, wide=.31)[s.shape] + ((s.draw if draw is None else draw) + s.walk(**k)) / FIELD
    def game(s, **k): return dict(tall=.35, wide=.31)[s.shape] + 1.1 * (s.draw + s.walk(**k) + 75000) / FIELD
PX = dict(tall=112 * 128, wide=128 * 88)
def q(a): return ' '.join('%.2f' % x for x in np.percentile(a, [50, 95, 99, 100]))
def cat(l, f): return np.concatenate([f(x) for x in l])
def left(l):
    px = PX[l[0].shape]; m = lambda f: 100 * cat(l, f).mean()
    return dict(changed=m(lambda s: s['changed'] > 0), clear=m(lambda s: s['over10'] > .01 * px), plain=m(lambda s: s['cutarea'] > .25 * px), lost3=m(lambda s: s['lost3'] > 0), near=m(lambda s: s['cut512'] > 0), near256=m(lambda s: s['cut256'] > 0), cut=m(lambda s: s['ncut'] > 0),
                nocut=m(lambda s: (s['changed'] > 0) & (s['ncut'] == 0)), j1=12 * m(lambda s: s['jump10'] > .01 * px), j10=12 * m(lambda s: s['jump10'] > .1 * px), j25=12 * m(lambda s: s['jump10'] > .25 * px), flips=12 * m(lambda s: s['flips']), hole=cat(l, lambda s: s['hole']).max())
