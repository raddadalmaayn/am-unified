# Lifecycle scenario runs

1. life11 (binary a1806632..., commit ecd829a): ran to completion, but its final
   ledger walk read events through ProvenanceContract:GetAssetHistory, which
   failed schema validation for every asset holding an authorization event
   (LinkedRatingID absent; contract API treated it as required). The walk
   therefore recorded empty event lists. Kept as lifecycle_scenario_life11_schema_bug.json.
2. life12 (binary fd688da8..., commit d1f2efd, which marks the field optional;
   no write-path change): the run reported in the manuscript.
