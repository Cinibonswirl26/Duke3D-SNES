#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-2.0-or-later
"""Draws chosen pictures on the emulated GSU, 5 clocks for each byte read from RAM, and keeps their clocks.

  measure(rules file, rule, {(set, shape): numbers of pictures}) -> {(set, shape): {number: clocks}}
Every picture must be the one of the Go reference, byte for byte, and no bus rule may be broken."""
import json, os, subprocess, sys, multiprocessing as mp
sys.dont_write_bytecode = True
F = os.path.dirname(os.path.abspath(__file__)) + '/'
sys.path[:0] = [F, F + 'emu/tests/emu', F + 'emu/tests/harness', F + 'emu/tools', F + 'emu/content/original/gen']
from sets import *
JOBS = int(os.environ.get("JOBS") or 3)


def _job(job):
    rules, rule, name, shape, which = job
    looked = _look(rules, rule, name, shape, which)
    import test_walk
    return test_walk.draw(shape, looked, 0)


def _look(rules, rule, name, shape, which):
    import test_walk
    os.chdir(F + 'emu')
    grp = os.environ['SLIPWAY_GRP'] if ALL[name][0] == 'real' else 'made'
    out = subprocess.run([F + 'fit', 'lists', grp, shape, f'{F}tables/{shape}.bin', ALL[name][1], rules, rule, ','.join(map(str, which))], capture_output=True, check=True, env=dict(os.environ, GOMAXPROCS='1'))
    class O: returncode, stdout, stderr = 0, out.stdout, b''
    real = test_walk.subprocess.run; test_walk.subprocess.run = lambda *a, **k: O
    try: return test_walk.look('x', shape, 1)
    finally: test_walk.subprocess.run = real


def kept(rule): return f'{F}meas/{rule}.json'


def load(rule):
    try: return {tuple(k.split('/')): {int(i): c for i, c in v.items()} for k, v in json.load(open(kept(rule))).items()}
    except FileNotFoundError: return {}


def measure(rules, rule, want, say=True):
    os.makedirs(F + 'meas', exist_ok=True)
    rules = os.path.abspath(rules)
    have, jobs = load(rule), []
    for key, which in want.items():
        which = [int(i) for i in which if int(i) not in have.get(key, {})]
        jobs += [(rules, rule, *key, which[i:i + 90]) for i in range(0, len(which), 90)]
    with mp.get_context('fork').Pool(JOBS, maxtasksperchild=1) as pool:
        for n, (job, (wrong, bus, clocks)) in enumerate(zip(jobs, pool.imap(_job, jobs, chunksize=1))):
            key, which = job[2:4], job[4]
            if wrong or any(bus): raise SystemExit(f'{key}: wrong pictures {wrong}, illegal bus accesses {bus}')
            have.setdefault(key, {}).update(zip(which, clocks))
            if n % 12 == 11 or n == len(jobs) - 1:
                json.dump({'/'.join(k): v for k, v in have.items()}, open(kept(rule) + '.new', 'w')); os.replace(kept(rule) + '.new', kept(rule))
    return have


if __name__ == '__main__':      # gsu.py RULES.json RULE SET SHAPE N,N,...
    import time; t = time.time()
    m = measure(sys.argv[1], sys.argv[2], {(sys.argv[3], sys.argv[4]): list(map(int, sys.argv[5].split(',')))})
    print(m[sys.argv[3], sys.argv[4]], round(time.time() - t, 1), 's')
