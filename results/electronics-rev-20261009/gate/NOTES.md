# Gate test runs

1. First run on namespace scen11 (2026-10-09 ~01:28Z) aborted after 7 of the 10
   planned overturned disputes: Org2 Admin's stake fell below the 10,000 minimum
   ("insufficient stake: have 9565.94, require 10000.00" at SubmitRating ev-7).
   No result file was written. Script fixed (initial stake 100,000).
2. Second run on scen11 (gate_test_scen11_second_run.json): decisions as designed,
   but the low-weight rater had accumulated 7 + 10 = 17 overturned ratings across
   both runs (weight 0.173624 = Equation weight with beta_m = 19, alpha_m = 2).
   Kept as a record; not used in the manuscript.
3. Third run on a fresh namespace gate11 (gate_test.json): the run reported in
   the manuscript, with exactly 10 overturned ratings.
