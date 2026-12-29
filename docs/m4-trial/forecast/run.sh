#!/bin/sh
# SPDX-License-Identifier: GPL-2.0-or-later
# Counts all sets with the rules of final.json and draws chosen pictures on the emulated GSU.
# README.md one folder up says what has to be in place. About one hour on four cores.
set -e
cd "$(dirname "$0")"
export COLUMNS_=512 JOBS=3
mkdir -p base full meas
for N in $(python3 -c "
import sets
G = {}
for n, v in sets.ALL.items(): G.setdefault(v[2], []).append(n)
print(' '.join(map(','.join, G.values())))"); do
  python3 run.py base $N
  python3 run.py rules $N final.json full 1 1
  for r in final none lower; do python3 pick.py $N $r; done
done
python3 tables.py none,final,lower
