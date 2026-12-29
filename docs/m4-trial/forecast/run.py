#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Runs the program 'fit' over sets, at most 3 at a time.

  run.py base SETS
  run.py rules SETS RULES.json OUTDIR EVERY MOTION [SHAPES]
SETS: names of sets.py, separated by commas; 'fit' = those that the rule is fitted to, 'check' = the others."""
import os, subprocess, sys, time
from concurrent.futures import ThreadPoolExecutor
sys.dont_write_bytecode = True
F = os.path.dirname(os.path.abspath(__file__)) + '/'
sys.path.insert(0, F)
from sets import *
def chosen(a): return list(SETS) if a == 'fit' else list(CHECK) if a == 'check' else list(CROWD) if a == 'crowd' else list(LAST) if a == 'last' else a.split(',')
def file(n): return os.environ['SLIPWAY_GRP'] if ALL[n][0] == 'real' else 'made'
def go(cmd):
    t = time.time(); subprocess.run([F + 'fit', *cmd], check=True, env=dict(os.environ, GOMAXPROCS='1', GOGC='200')); return time.time() - t
def base(names):
    J = [['base', file(n), sh, f'{F}tables/{sh}.bin', ALL[n][1], f'{F}base/{n}_{sh}.bin'] for n in names for sh in SHAPES if not os.path.exists(f'{F}base/{n}_{sh}.bin')]
    with ThreadPoolExecutor(3) as e: list(e.map(go, J))
def rules(names, rule, out, every=1, motion=0, shapes=SHAPES):
    os.makedirs(out, exist_ok=True)
    J = [['rules', file(n), sh, f'{F}tables/{sh}.bin', ALL[n][1], f'{F}base/{n}_{sh}.bin', rule, f'{out}/{n}_{sh}_', str(every), str(motion)] for n in names for sh in shapes]
    with ThreadPoolExecutor(3) as e: list(e.map(go, J))
if __name__ == '__main__':
    t = time.time(); a = sys.argv[1:]
    if a[0] == 'base': base(chosen(a[1]))
    else: rules(chosen(a[1]), a[2], a[3], int(a[4]), int(a[5]), a[6].split(',') if len(a) > 6 else SHAPES)
    print('seconds', round(time.time() - t))
