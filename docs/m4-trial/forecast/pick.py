# SPDX-License-Identifier: GPL-2.0-or-later
"""Picks pictures of the fresh sets by many signs and draws them on the emulated GSU (harness of the project)."""
from mine import *
import gsu, sets
SIGNS = 'Pieces n Listed Found Compared Broad Cover Grates Lines Textures Fills Slopes PutColumns size spent Openings Walls Seen Parts Filled DWallPixels DSpritePixels DLargeColumns DWallRepeats XMaskedPixels XThingTops DLineColumns DFillPixels'.split()
def choose(s, top=40, each=6, rnd=40, seed=5):
    ok = np.flatnonzero(s['size'] <= 8192); w = [ok[np.argsort(-s.fields(draw=s.formula, g=g)[ok])[:top]] for g in (1, 1.5)]
    w += [ok[np.argsort(-s[k][ok], kind='stable')[:each]] for k in SIGNS]
    w.append(np.random.default_rng(seed).choice(ok, rnd, replace=False))
    return np.unique(np.concatenate(w))
if __name__ == '__main__':
    A = os.path.dirname(os.path.abspath(__file__)); names, rule = sys.argv[1].split(','), sys.argv[2]
    own, none = {}, {}
    for n in names:
        for sh in ('tall', 'wide'):
            s = Set(A, n, sh, rule); w = choose(s)
            if rule == 'none': none[n, sh] = [int(i) for i in w]
            else: own[n, sh] = [int(i) for i in w if s.own[i]]; none[n, sh] = [int(i) for i in w if not s.own[i]]
    print(sum(map(len, own.values())), sum(map(len, none.values())), flush=True)
    if own: gsu.measure('final.json', rule, own)
    gsu.measure('none.json', 'none', none)
