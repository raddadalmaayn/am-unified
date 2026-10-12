#!/bin/bash
# step.sh — one open-loop load step: offered RATE tx/s split over enough client
# processes that none is asked for more than PER_PROC tx/s (actors striped so
# processes never rate the same supplier), then merged by summarize.py.
# Usage: step.sh DIR RATE DURATION WARMUP CC POOL CHANNEL SEED
DIR=$1; RATE=$2; DUR=$3; WARM=$4; CC=$5; POOL=$6; CH=$7; SEED=${8:-1}
PER_PROC=${PER_PROC:-40}
P=$(python3 -c "import math;print(max(1,math.ceil($RATE/$PER_PROC)))")
R=$(python3 -c "print($RATE/$P)")
mkdir -p "$DIR"
# Asset IDs must never repeat across steps, sweeps or reruns (a repeated genesis
# event is rejected), so every step gets a unique run id.
RUNID="$(basename "$(dirname "$DIR")")-$(basename "$DIR")-$(date +%s%N | cut -c1-13)"
cd ${LABC:-$HOME/lab/client}
for k in $(seq 0 $((P-1))); do
  timeout $((DUR+300)) node load.js --mode open --rate "$R" --duration "$DUR" --warmup "$WARM" --cc "$CC" \
    --pool "$POOL" --pool-offset "$k" --pool-stride "$P" --channel "$CH" --seed $((SEED*100+k)) \
    --out "$DIR/p$k" --label "$RUNID-p$k" > "$DIR/p$k.log" 2>&1 &
done
wait
python3 summarize.py "$DIR"
