# The trial behind the M4 plan

Kept so that step 0 of [`../m4-plan.md`](../m4-plan.md) has the exact arithmetic, and so that every number of the plan
can be counted again. It is not part of the build, and it goes away when step 0 is done.

- `trial.patch`: the trial, as a change of commit `38b35d3`. The rules are in `converter/internal/spec` (`batch.go`,
  `limit.go`, `walk.go`, `enter.go`, `things.go`), a second version of some of them in `words.go`, the counting in
  `converter/internal/contract/fit`.
- `forecast/`: the price list (`mine.py`), the sets of pictures (`sets.py`) and the tables.

Four things differ from the rules in [`../m4-rules.md`](../m4-rules.md): the 8 more bits for the direction of short
sides, the full queue, the limit of sloping planes, and flat objects first in the lists.

## Count again

It needs Go, Python with numpy, and what `make test` builds. Nothing from your GRP file is written into the repository
as long as you work in a copy:

```sh
git worktree add --detach ../trial 38b35d3 && cp -r docs/m4-trial ../trial/
cd ../trial && patch -p1 < m4-trial/trial.patch
make test                       # builds the GSU code that the drawing needs
cd m4-trial/forecast
export SLIPWAY_GRP=/path/to/your.grp
mkdir -p tables && cp ../../build/tall/tables.bin tables/tall.bin && cp ../../build/wide/tables.bin tables/wide.bin
ln -s ../.. emu
(cd ../../converter && go build -o ../m4-trial/forecast/fit ./internal/contract/fit)
sh run.sh
```

`SLIPWAY_GRP` is only needed for the sets of kind `real`; those of kind `made` use the made-up levels of this project.
