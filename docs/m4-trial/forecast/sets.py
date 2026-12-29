# SPDX-License-Identifier: GPL-2.0-or-later
"""The sets of pictures. SETS and EXTRA hold seeds that were never used to fit the limit of work."""
SETS = {}
for s in (21, 22, 23, 24, 25, 26): SETS[f'r{s}'] = ('real', f'views:{s}:300', 'random views')
for s in (21, 22, 23): SETS[f'o{s}'] = ('real', f'open:{s}:300', 'random views, all doors open')
for s in (21, 22, 23, 24): SETS[f'w{s}'] = ('real', f'move:{s}:3:800', 'ordinary walks')
for s in (21, 22, 23, 24, 25, 26): SETS[f'b{s}'] = ('real', f'move:{s}:-10:240', 'walks from busy places')
for s in (21, 22, 23, 24, 25, 26): SETS[f'm{s}'] = ('made', f'move:{s}:3:800', 'made levels, walks')
EXTRA = {}
for s in (21, 22): EXTRA[f'q{s}'] = ('real', f'moveopen:{s}:-10:240', 'walks from busy places, all doors open')
for s in (21, 22, 23): EXTRA[f'e{s}'] = ('real', f'eyes:{s}:300', 'random views, other eye heights and horizons')
for s in (21, 22): EXTRA[f'n{s}'] = ('made', f'eyes:{s}:300', 'made levels, other eye heights and horizons')
EXTRA['c21'] = ('real', 'crowd:21:300', 'beside the longest lists')
for s in (31, 32, 33): EXTRA[f'v{s}'] = ('made', f'views:{s}:2000', 'made levels, random views')
EXTRA['vo31'] = ('made', 'open:31:2000', 'made levels, random views, all doors open')
for s in (31, 32, 33): EXTRA[f'k{s}'] = ('real', f'views:{s}:3000', 'random views, many')
CHECK = CROWD = LAST = {}
# those of the fit
ORIG = {}
for s in (1, 7, 2, 5): ORIG[f'r{s}'] = ('real', f'views:{s}:300', 'random views')
ORIG['o1'] = ('real', 'open:1:300', 'random views, all doors open')
for s in (1, 2, 3, 4): ORIG[f'w{s}'] = ('real', f'move:{s}:3:800', 'ordinary walks')
for s in (1, 2, 3, 4): ORIG[f'b{s}'] = ('real', f'move:{s}:-10:240', 'walks from busy places')
for s in (1, 2, 3, 4, 5, 6): ORIG[f'm{s}'] = ('made', f'move:{s}:3:800', 'made levels, walks')
# only to check the final rule: nothing was fitted to them

for s in (3, 4, 6, 8, 9): ORIG[f'r{s}'] = ('real', f'views:{s}:300', 'random views')
ORIG['o2'] = ('real', 'open:2:300', 'random views, all doors open')
for s in (5, 6): ORIG[f'w{s}'] = ('real', f'move:{s}:3:800', 'ordinary walks')
for s in (5, 6, 7, 8): ORIG[f'b{s}'] = ('real', f'move:{s}:-10:240', 'walks from busy places')
for s in (7, 8, 9, 10): ORIG[f'm{s}'] = ('made', f'move:{s}:3:800', 'made levels, walks')
# places in and beside the pieces with the longest lists of objects
# looked at once, after the rule was settled

for s in (11, 12, 13): ORIG[f'r{s}'] = ('real', f'views:{s}:300', 'random views')
ORIG['o3'] = ('real', 'open:3:300', 'random views, all doors open')
for s in (7, 8, 9): ORIG[f'w{s}'] = ('real', f'move:{s}:3:800', 'ordinary walks')
for s in (9, 10, 11): ORIG[f'b{s}'] = ('real', f'move:{s}:-10:240', 'walks from busy places')
for s in (11, 12, 13): ORIG[f'm{s}'] = ('made', f'move:{s}:3:800', 'made levels, walks')

ALL = {**SETS, **EXTRA, **ORIG}
SHAPES = ('tall', 'wide')
