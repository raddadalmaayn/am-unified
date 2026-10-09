package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// ============================================================================
// INTEGRATION CONTRACT
// ============================================================================

// IntegrationContract bridges the provenance and reputation subsystems.
//  1. Atomic provenance-plus-reputation recording – a single blockchain
//     transaction records a lifecycle outcome AND applies the reputation update
//     it implies, so the two cannot diverge. Outcome records are never gated:
//     an event that has already happened, including a nonconformity, is always
//     recordable.
//  2. Reputation-gated authorization – before an activity starts, an
//     authorization event checks the actor against a reputation gate. Gates
//     apply only to authorization events, which carry no rating.
//  3. Unified trust reports – a single query returns the full provenance
//     history of a part alongside the trust scores of every actor involved.
type IntegrationContract struct {
	contractapi.Contract
}

// ============================================================================
// REPUTATION GATE MANAGEMENT
// ============================================================================

// SetReputationGate defines or updates the minimum reputation an actor must
// hold before an activity of the given authorization event type is authorized.
// Only callable by admins, and only for authorization event types: an event
// that records an outcome can never carry a gate.
//
// Parameters:
//
//	eventType     – an authorization event type (e.g. "PRINT_JOB_START")
//	dimension     – the reputation dimension to check (e.g. "quality")
//	minScoreStr   – minimum posterior mean in [0, 1]
//	minEventsStr  – minimum number of recorded ratings
//	maxCIWidthStr – maximum width of the 95% Beta credible interval in [0, 1]; "0" disables
//	enforcedStr   – "true" to actively refuse under-threshold actors
func (ic *IntegrationContract) SetReputationGate(
	ctx contractapi.TransactionContextInterface,
	eventType string,
	dimension string,
	minScoreStr string,
	minEventsStr string,
	maxCIWidthStr string,
	enforcedStr string,
) error {
	if !isAdmin(ctx) {
		return fmt.Errorf("unauthorized: admin role required")
	}

	minScore, err := strconv.ParseFloat(minScoreStr, 64)
	if err != nil || minScore < 0 || minScore > 1 {
		return fmt.Errorf("invalid minScore: must be in [0, 1]")
	}

	minEvents, err := strconv.Atoi(minEventsStr)
	if err != nil || minEvents < 0 {
		return fmt.Errorf("invalid minEvents: must be a non-negative integer")
	}

	maxCIWidth, err := strconv.ParseFloat(maxCIWidthStr, 64)
	if err != nil || maxCIWidth < 0 || maxCIWidth > 1 {
		return fmt.Errorf("invalid maxCIWidth: must be in [0, 1] (0 = disabled)")
	}

	enforced := enforcedStr == "true"

	config, err := getConfig(ctx)
	if err != nil {
		return err
	}
	if !isAuthorizationEvent(config, eventType) {
		return fmt.Errorf(
			"%s is not an authorization event type: gates apply only to authorizing a future activity, never to recording an outcome",
			eventType)
	}
	if !config.ValidDimensions[dimension] {
		return fmt.Errorf("unknown dimension: %s", dimension)
	}

	nowTs, err := getTxNow(ctx)
	if err != nil {
		return err
	}

	gate := ReputationGate{
		EventType:   eventType,
		Dimension:   dimension,
		MinScore:    minScore,
		MinEvents:   minEvents,
		MaxCIWidth:  maxCIWidth,
		Enforced:    enforced,
		LastUpdated: nowTs,
	}

	gateJSON, err := json.Marshal(gate)
	if err != nil {
		return fmt.Errorf("failed to marshal gate: %v", err)
	}

	gateKey := fmt.Sprintf("REP_GATE:%s", eventType)
	if err := ctx.GetStub().PutState(gateKey, gateJSON); err != nil {
		return fmt.Errorf("failed to store gate: %v", err)
	}

	payload := map[string]interface{}{
		"eventType": eventType, "dimension": dimension,
		"minScore": minScore, "minEvents": minEvents,
		"maxCIWidth": maxCIWidth, "enforced": enforced,
	}
	payloadJSON, _ := json.Marshal(payload)
	ctx.GetStub().SetEvent("ReputationGateSet", payloadJSON)

	return nil
}

// GetReputationGate retrieves the reputation gate for a given event type.
func (ic *IntegrationContract) GetReputationGate(
	ctx contractapi.TransactionContextInterface,
	eventType string,
) (*ReputationGate, error) {
	gateKey := fmt.Sprintf("REP_GATE:%s", eventType)
	gateJSON, err := ctx.GetStub().GetState(gateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to read gate: %v", err)
	}
	if gateJSON == nil {
		return nil, fmt.Errorf("no reputation gate set for event type: %s", eventType)
	}

	var gate ReputationGate
	if err := json.Unmarshal(gateJSON, &gate); err != nil {
		return nil, fmt.Errorf("failed to unmarshal gate: %v", err)
	}

	return &gate, nil
}

// gateDecision is the outcome of evaluating an actor against a gate.
type gateDecision struct {
	GateFound   bool
	Gate        ReputationGate
	Score       float64
	TotalEvents int
	CILow       float64
	CIHigh      float64
	CIWidth     float64
	ScoreOK     bool
	EventsOK    bool
	CIOK        bool
	Eligible    bool
}

// evaluateGate checks actorID against the gate on eventType at time nowTs. It
// fails closed: a ledger read error or an unreadable gate record is an error,
// never a pass. A missing or unenforced gate is eligible.
func evaluateGate(
	ctx contractapi.TransactionContextInterface,
	config *SystemConfig,
	eventType string,
	actorID string,
	nowTs int64,
) (*gateDecision, error) {
	gateJSON, err := ctx.GetStub().GetState(fmt.Sprintf("REP_GATE:%s", eventType))
	if err != nil {
		return nil, fmt.Errorf("failed to read gate: %v", err)
	}
	dec := &gateDecision{Eligible: true}
	if gateJSON == nil {
		return dec, nil
	}
	if err := json.Unmarshal(gateJSON, &dec.Gate); err != nil {
		return nil, fmt.Errorf("failed to unmarshal gate: %v", err)
	}
	dec.GateFound = true

	rep, err := getOrInitReputation(ctx, actorID, dec.Gate.Dimension, config, nowTs)
	if err != nil {
		return nil, err
	}
	effectiveRep := applyDynamicDecay(rep, config, nowTs)
	dec.Score = effectiveRep.Alpha / (effectiveRep.Alpha + effectiveRep.Beta)
	ci := credibleInterval(effectiveRep.Alpha, effectiveRep.Beta)
	dec.CILow, dec.CIHigh = ci[0], ci[1]
	dec.CIWidth = ci[1] - ci[0]
	dec.TotalEvents = rep.TotalEvents

	dec.ScoreOK = dec.Score >= dec.Gate.MinScore
	dec.EventsOK = rep.TotalEvents >= dec.Gate.MinEvents
	dec.CIOK = dec.Gate.MaxCIWidth == 0 || dec.CIWidth <= dec.Gate.MaxCIWidth
	dec.Eligible = !dec.Gate.Enforced || (dec.ScoreOK && dec.EventsOK && dec.CIOK)
	return dec, nil
}

// CheckActorEligibility determines whether an actor meets the reputation gate
// for an authorization event type (read-only; evaluated at the peer's clock).
func (ic *IntegrationContract) CheckActorEligibility(
	ctx contractapi.TransactionContextInterface,
	actorID string,
	eventType string,
) (map[string]interface{}, error) {
	config, err := getConfig(ctx)
	if err != nil {
		return nil, err
	}
	dec, err := evaluateGate(ctx, config, eventType, actorID, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	if !dec.GateFound {
		return map[string]interface{}{
			"eligible":  true,
			"actorId":   actorID,
			"eventType": eventType,
			"reason":    "no gate configured",
		}, nil
	}
	return map[string]interface{}{
		"eligible":       dec.Eligible,
		"actorId":        actorID,
		"eventType":      eventType,
		"dimension":      dec.Gate.Dimension,
		"score":          dec.Score,
		"requiredScore":  dec.Gate.MinScore,
		"totalEvents":    dec.TotalEvents,
		"requiredEvents": dec.Gate.MinEvents,
		"confidenceLow":  dec.CILow,
		"confidenceHigh": dec.CIHigh,
		"ciWidth":        dec.CIWidth,
		"maxCIWidth":     dec.Gate.MaxCIWidth,
		"ciWidthBlocked": !dec.CIOK,
		"gateEnforced":   dec.Gate.Enforced,
	}, nil
}

// ============================================================================
// REPUTATION-GATED AUTHORIZATION
// ============================================================================

// AuthorizeActivity authorizes actorID to begin an activity on an asset, such
// as starting a print job, after checking the actor against the gate on
// activityType. It records an authorization event in the asset's history
// without changing its lifecycle stage and without producing a rating. If the
// actor fails an enforced gate the transaction is refused and nothing is
// written: no activity has occurred, so there is nothing to record.
//
// Returns the authorization transaction ID.
func (ic *IntegrationContract) AuthorizeActivity(
	ctx contractapi.TransactionContextInterface,
	assetID string,
	activityType string,
	actorID string,
	offChainDataHash string,
) (string, error) {
	config, err := getConfig(ctx)
	if err != nil {
		return "", err
	}
	nowTs, err := getTxNow(ctx)
	if err != nil {
		return "", err
	}
	dec, err := checkAuthorization(ctx, config, activityType, actorID, nowTs)
	if err != nil {
		return "", err
	}
	return recordAuthorizationEvent(ctx, assetID, activityType, actorID, offChainDataHash, dec)
}

// checkAuthorization validates an authorization request and evaluates the
// gate, returning an error if the actor is refused. Shared by the unified
// binary and the reputation chaincode of the InvokeChaincode arrangement.
func checkAuthorization(
	ctx contractapi.TransactionContextInterface,
	config *SystemConfig,
	activityType string,
	actorID string,
	nowTs int64,
) (*gateDecision, error) {
	if !isAuthorizationEvent(config, activityType) {
		return nil, fmt.Errorf("%s is not an authorization event type", activityType)
	}
	if config.EnforceMappingPolicy {
		actor, err := getActor(ctx, actorID)
		if err != nil {
			return nil, err
		}
		if actor == nil {
			return nil, fmt.Errorf("mapping policy: actor %s is not registered", actorID)
		}
	}
	dec, err := evaluateGate(ctx, config, activityType, actorID, nowTs)
	if err != nil {
		return nil, err
	}
	if !dec.Eligible {
		return nil, fmt.Errorf(
			"authorization refused: actor %s does not meet the reputation gate for %s: score=%.3f (required=%.3f), events=%d (required=%d), CI width=%.3f (max=%.3f)",
			actorID, activityType, dec.Score, dec.Gate.MinScore, dec.TotalEvents, dec.Gate.MinEvents,
			dec.CIWidth, dec.Gate.MaxCIWidth)
	}
	return dec, nil
}

// recordAuthorizationEvent writes an authorization event to the asset's
// history without changing its lifecycle stage. Shared by the unified binary
// and the provenance chaincode of the InvokeChaincode arrangement.
func recordAuthorizationEvent(
	ctx contractapi.TransactionContextInterface,
	assetID string,
	activityType string,
	actorID string,
	offChainDataHash string,
	dec *gateDecision,
) (string, error) {
	assetJSON, err := ctx.GetStub().GetState(assetID)
	if err != nil {
		return "", fmt.Errorf("failed to read asset: %v", err)
	}
	if assetJSON == nil {
		return "", fmt.Errorf("asset %s does not exist", assetID)
	}
	var asset Asset
	if err := json.Unmarshal(assetJSON, &asset); err != nil {
		return "", fmt.Errorf("failed to unmarshal asset: %v", err)
	}

	callerMSPID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return "", fmt.Errorf("failed to get MSPID: %v", err)
	}
	txID := ctx.GetStub().GetTxID()
	txTimestamp, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return "", fmt.Errorf("failed to get tx timestamp: %v", err)
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"authorizedActor": actorID,
		"gateFound":       dec.GateFound,
		"score":           dec.Score,
		"totalEvents":     dec.TotalEvents,
	})
	event := ProvenanceEvent{
		EventType:          activityType,
		AgentID:            callerMSPID,
		Timestamp:          txTimestamp.AsTime().UTC().Format(time.RFC3339),
		OffChainDataHash:   offChainDataHash,
		OnChainDataPayload: string(payload),
	}
	eventJSON, err := json.Marshal(event)
	if err != nil {
		return "", fmt.Errorf("failed to marshal event: %v", err)
	}
	if err := ctx.GetStub().PutState("EVENT_"+txID, eventJSON); err != nil {
		return "", fmt.Errorf("failed to store authorization event: %v", err)
	}

	// The authorization joins the asset's history but does not move its stage:
	// it records permission to act, not an act.
	asset.HistoryTxIDs = append(asset.HistoryTxIDs, txID)
	updatedAssetJSON, err := json.Marshal(asset)
	if err != nil {
		return "", fmt.Errorf("failed to marshal asset: %v", err)
	}
	if err := ctx.GetStub().PutState(assetID, updatedAssetJSON); err != nil {
		return "", fmt.Errorf("failed to update asset: %v", err)
	}

	ctx.GetStub().SetEvent("ActivityAuthorized", eventJSON)
	return txID, nil
}

// ============================================================================
// ATOMIC PROVENANCE + REPUTATION OPERATION
// ============================================================================

// bridgeProvenance is the provenance half of a bridge invocation.
type bridgeProvenance struct {
	Event          ProvenanceEvent
	LifecycleStage string
	TxID           string
	Timestamp      int64
}

// recordBridgeProvenance writes the provenance event and advances the asset.
// It is shared verbatim by the unified bridge and by the provenance chaincode
// of the InvokeChaincode arrangement.
func recordBridgeProvenance(
	ctx contractapi.TransactionContextInterface,
	assetID string,
	eventType string,
	offChainDataHash string,
	ratedActorID string,
	ratingValue float64,
) (*bridgeProvenance, error) {
	if err := assertEventTypeAllowed(eventType); err != nil {
		return nil, err
	}

	callerMSPID, err := ctx.GetClientIdentity().GetMSPID()
	if err != nil {
		return nil, fmt.Errorf("failed to get MSPID: %v", err)
	}

	txID := ctx.GetStub().GetTxID()

	txTimestamp, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return nil, fmt.Errorf("failed to get tx timestamp: %v", err)
	}
	ts := txTimestamp.AsTime().UTC().Format(time.RFC3339)

	event := ProvenanceEvent{
		EventType:        eventType,
		AgentID:          callerMSPID,
		Timestamp:        ts,
		OffChainDataHash: offChainDataHash,
	}

	// Determine lifecycle stage based on event type
	lifecycleStage := eventType
	switch eventType {
	case "MATERIAL_CERTIFICATION":
		event.SupplierID = ratedActorID
		lifecycleStage = "MATERIAL_CERTIFIED"
	case "PRINT_JOB":
		lifecycleStage = "PRINT_COMPLETE"
	case "INSPECTION":
		if ratingValue >= 0.5 {
			lifecycleStage = "INSPECTION_PASSED"
		} else {
			lifecycleStage = "INSPECTION_FAILED"
		}
	case "CERTIFICATION":
		if ratingValue >= 0.5 {
			lifecycleStage = "CERTIFIED"
		} else {
			lifecycleStage = "CERTIFICATION_FAILED"
		}
	}

	// Load the asset before writing anything: the predecessor assertion below
	// needs its current stage. A read error fails the transaction.
	assetJSON, err := ctx.GetStub().GetState(assetID)
	if err != nil {
		return nil, fmt.Errorf("failed to read asset: %v", err)
	}
	var asset Asset
	if assetJSON != nil {
		if err := json.Unmarshal(assetJSON, &asset); err != nil {
			return nil, fmt.Errorf("failed to unmarshal asset: %v", err)
		}
	} else {
		// Genesis event – create the asset
		asset = Asset{
			AssetID:      assetID,
			Owner:        callerMSPID,
			HistoryTxIDs: []string{},
		}
	}

	// Enforce the same lifecycle state machine as the dedicated provenance
	// functions, so the bridge cannot be used to skip an intervening event.
	if err := assertLifecyclePredecessor(eventType, asset.CurrentLifecycleStage); err != nil {
		return nil, err
	}

	eventJSON, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal event: %v", err)
	}
	if err := ctx.GetStub().PutState("EVENT_"+txID, eventJSON); err != nil {
		return nil, fmt.Errorf("failed to store provenance event: %v", err)
	}

	asset.CurrentLifecycleStage = lifecycleStage
	asset.HistoryTxIDs = append(asset.HistoryTxIDs, txID)

	updatedAssetJSON, err := json.Marshal(asset)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal asset: %v", err)
	}
	if err := ctx.GetStub().PutState(assetID, updatedAssetJSON); err != nil {
		return nil, fmt.Errorf("failed to update asset: %v", err)
	}

	return &bridgeProvenance{
		Event:          event,
		LifecycleStage: lifecycleStage,
		TxID:           txID,
		Timestamp:      txTimestamp.AsTime().Unix(),
	}, nil
}

// validateBridgeRater checks who may rate whom for this event and returns the
// caller's identity key. Outside the enforced mapping policy only the
// identity-level self-rating guard applies. Under it the event must have a
// mapping rule, the dimension must be one the rule allows, the rated label must
// be registered with the rule's rated role in another organization, and the
// submitting organization must hold one of the rule's submitter roles.
func validateBridgeRater(
	ctx contractapi.TransactionContextInterface,
	config *SystemConfig,
	eventType string,
	ratedActorID string,
	dimension string,
) (string, error) {
	if isAuthorizationEvent(config, eventType) {
		return "", fmt.Errorf("%s is an authorization event and carries no rating: use AuthorizeActivity", eventType)
	}
	if !config.ValidDimensions[dimension] {
		return "", fmt.Errorf("invalid dimension: %s", dimension)
	}
	callerKey, callerMSP, callerCN, err := callerIdentity(ctx)
	if err != nil {
		return "", err
	}
	if err := assertNotSelfRating(callerKey, callerCN, ratedActorID); err != nil {
		return "", err
	}
	if !config.EnforceMappingPolicy {
		return callerKey, nil
	}

	rule, err := getMappingRule(ctx, eventType)
	if err != nil {
		return "", err
	}
	if rule == nil {
		return "", fmt.Errorf("mapping policy: no mapping rule for event type %s", eventType)
	}
	dimOK := false
	for _, d := range rule.Dimensions {
		if d == dimension {
			dimOK = true
			break
		}
	}
	if !dimOK {
		return "", fmt.Errorf("mapping policy: %s does not rate dimension %s", eventType, dimension)
	}
	actor, err := assertCounterparty(ctx, callerMSP, ratedActorID)
	if err != nil {
		return "", err
	}
	if actor.Role != rule.RatedRole {
		return "", fmt.Errorf("mapping policy: %s rates a %s, but %s is registered as %s",
			eventType, rule.RatedRole, ratedActorID, actor.Role)
	}
	submitterOK := false
	for _, r := range rule.SubmitterRoles {
		has, err := mspHasRole(ctx, callerMSP, r)
		if err != nil {
			return "", err
		}
		if has {
			submitterOK = true
			break
		}
	}
	if !submitterOK {
		return "", fmt.Errorf("mapping policy: %s holds none of the roles %v allowed to submit %s",
			callerMSP, rule.SubmitterRoles, eventType)
	}
	return callerKey, nil
}

// applyBridgeRating performs the reputation half of a bridge invocation: rater
// validation, stake check, rater weight, rating record and accumulator update.
// It is shared verbatim by the unified bridge and by the reputation chaincode
// of the InvokeChaincode arrangement.
func applyBridgeRating(
	ctx contractapi.TransactionContextInterface,
	assetID string,
	eventType string,
	ratedActorID string,
	ratingValue float64,
	dimension string,
	evidenceHash string,
) (string, error) {
	config, err := getConfig(ctx)
	if err != nil {
		return "", err
	}
	callerID, err := validateBridgeRater(ctx, config, eventType, ratedActorID, dimension)
	if err != nil {
		return "", err
	}

	txID := ctx.GetStub().GetTxID()
	txTimestamp, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return "", fmt.Errorf("failed to get tx timestamp: %v", err)
	}
	txNowTs := txTimestamp.GetSeconds()

	// Verify caller has minimum stake to rate
	callerStake, err := getOrInitStake(ctx, callerID, txNowTs)
	if err != nil {
		return "", fmt.Errorf("failed to get caller stake: %v", err)
	}
	if callerStake.Balance < config.MinStakeRequired {
		return "", fmt.Errorf("caller has insufficient stake to submit ratings: have %.2f, require %.2f",
			callerStake.Balance, config.MinStakeRequired)
	}

	rc := &ReputationContract{}
	weight, err := rc.calculateRaterWeight(ctx, callerID, dimension, txNowTs)
	if err != nil {
		return "", fmt.Errorf("failed to calculate rater weight: %v", err)
	}

	timestamp := txTimestamp.AsTime().Unix()
	ratingID := generateRatingID(callerID, ratedActorID, dimension, timestamp, txID)

	rating := Rating{
		RatingID:      ratingID,
		RaterID:       callerID,
		ActorID:       ratedActorID,
		Dimension:     dimension,
		Value:         ratingValue,
		Weight:        weight,
		Evidence:      evidenceHash,
		Timestamp:     timestamp,
		TxID:          txID,
		LinkedAssetID: assetID,
		LinkedEventTx: txID,
	}

	ratingJSON, err := json.Marshal(rating)
	if err != nil {
		return "", fmt.Errorf("failed to marshal rating: %v", err)
	}
	if err := ctx.GetStub().PutState(ratingID, ratingJSON); err != nil {
		return "", fmt.Errorf("failed to store rating: %v", err)
	}

	if err := rc.updateReputation(ctx, &rating, txNowTs); err != nil {
		return "", fmt.Errorf("failed to update reputation: %v", err)
	}
	return ratingID, nil
}

// writeBridgeLink stores the bidirectional provenance–reputation link and
// records the rating ID on the provenance event.
func writeBridgeLink(
	ctx contractapi.TransactionContextInterface,
	assetID string,
	prov *bridgeProvenance,
	ratingID string,
	ratedActorID string,
) error {
	link := ProvenanceRepLink{
		AssetID:    assetID,
		EventTxID:  prov.TxID,
		RatingID:   ratingID,
		EventType:  prov.Event.EventType,
		RatedActor: ratedActorID,
		CreatedAt:  prov.Timestamp,
	}
	linkJSON, err := json.Marshal(link)
	if err != nil {
		return fmt.Errorf("failed to marshal link: %v", err)
	}
	linkKey := fmt.Sprintf("PROV_REP_LINK:%s:%s", assetID, prov.TxID)
	if err := ctx.GetStub().PutState(linkKey, linkJSON); err != nil {
		return fmt.Errorf("failed to store link: %v", err)
	}

	prov.Event.LinkedRatingID = ratingID
	updatedEventJSON, err := json.Marshal(prov.Event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %v", err)
	}
	if err := ctx.GetStub().PutState("EVENT_"+prov.TxID, updatedEventJSON); err != nil {
		return fmt.Errorf("failed to update provenance event: %v", err)
	}
	return nil
}

// RecordProvenanceWithReputation is the key integration function. In a SINGLE
// atomic transaction it:
//  1. Records a provenance event on the AM part's lifecycle chain (with the
//     lifecycle predecessor assertion).
//  2. Applies the reputation rating the event implies for the rated actor.
//  3. Stores a bidirectional link between the provenance event and the rating.
//
// The bridge records outcomes and is never gated by reputation: refusing to
// record an outcome that has already happened would compromise traceability.
//
// Parameters:
//
//	assetID          – the AM part asset ID
//	eventType        – an outcome event (constrained or unconstrained); never an authorization event
//	offChainDataHash – SHA-256 hash of the off-chain evidence document
//	ratedActorID     – the actor label whose reputation is updated
//	ratingValueStr   – the outcome value in [0.0, 1.0]
//	dimension        – the reputation dimension (quality, delivery, compliance, warranty)
//	evidenceHash     – hash of supporting evidence for the rating
//
// Returns: ratingID (for audit trail)
func (ic *IntegrationContract) RecordProvenanceWithReputation(
	ctx contractapi.TransactionContextInterface,
	assetID string,
	eventType string,
	offChainDataHash string,
	ratedActorID string,
	ratingValueStr string,
	dimension string,
	evidenceHash string,
) (string, error) {
	ratingValue, err := strconv.ParseFloat(ratingValueStr, 64)
	if err != nil || ratingValue < 0 || ratingValue > 1 {
		return "", fmt.Errorf("invalid ratingValue: must be in [0, 1]")
	}

	prov, err := recordBridgeProvenance(ctx, assetID, eventType, offChainDataHash, ratedActorID, ratingValue)
	if err != nil {
		return "", err
	}

	ratingID, err := applyBridgeRating(ctx, assetID, eventType, ratedActorID, ratingValue, dimension, evidenceHash)
	if err != nil {
		return "", err
	}

	if err := writeBridgeLink(ctx, assetID, prov, ratingID, ratedActorID); err != nil {
		return "", err
	}

	payload := map[string]interface{}{
		"assetId":        assetID,
		"eventType":      eventType,
		"lifecycleStage": prov.LifecycleStage,
		"ratedActorId":   ratedActorID,
		"ratingId":       ratingID,
		"ratingValue":    ratingValue,
		"dimension":      dimension,
		"txId":           prov.TxID,
	}
	payloadJSON, _ := json.Marshal(payload)
	ctx.GetStub().SetEvent("ProvenanceWithReputation", payloadJSON)

	return ratingID, nil
}

// ============================================================================
// UNIFIED QUERY FUNCTIONS
// ============================================================================

// GetPartTrustReport generates a comprehensive trust report for a single AM part.
// It returns:
//   - Full provenance history of the asset
//   - Reputation scores (all dimensions, with decay applied) for every actor
//     that appears in the provenance history
//   - All reputation ratings that are directly linked to provenance events
func (ic *IntegrationContract) GetPartTrustReport(
	ctx contractapi.TransactionContextInterface,
	assetID string,
) (*PartTrustReport, error) {
	assetJSON, err := ctx.GetStub().GetState(assetID)
	if err != nil || assetJSON == nil {
		return nil, fmt.Errorf("asset not found: %s", assetID)
	}

	var asset Asset
	if err := json.Unmarshal(assetJSON, &asset); err != nil {
		return nil, fmt.Errorf("failed to unmarshal asset: %v", err)
	}

	config, err := getConfig(ctx)
	if err != nil {
		return nil, err
	}

	queryNowTs := time.Now().Unix()
	report := &PartTrustReport{
		AssetID:           assetID,
		CurrentStage:      asset.CurrentLifecycleStage,
		ProvenanceHistory: []ProvenanceEvent{},
		ActorTrustScores:  make(map[string]ActorReputationSummary),
		LinkedRatings:     []Rating{},
		GeneratedAt:       queryNowTs,
	}

	seenActors := make(map[string]bool)

	for _, txID := range asset.HistoryTxIDs {
		eventJSON, err := ctx.GetStub().GetState("EVENT_" + txID)
		if err != nil || eventJSON == nil {
			continue
		}

		var event ProvenanceEvent
		if err := json.Unmarshal(eventJSON, &event); err != nil {
			continue
		}

		report.ProvenanceHistory = append(report.ProvenanceHistory, event)
		seenActors[event.AgentID] = true

		if event.LinkedRatingID != "" {
			ratingJSON, _ := ctx.GetStub().GetState(event.LinkedRatingID)
			if ratingJSON != nil {
				var rating Rating
				if err := json.Unmarshal(ratingJSON, &rating); err == nil {
					report.LinkedRatings = append(report.LinkedRatings, rating)
					seenActors[rating.ActorID] = true
				}
			}
		}
	}

	dimensions := []string{"quality", "delivery", "compliance", "warranty"}
	for actorID := range seenActors {
		if actorID == "" {
			continue
		}
		summary := ActorReputationSummary{
			ActorID:    actorID,
			Dimensions: make(map[string]DimensionScore),
		}
		totalRatings := 0

		for _, dim := range dimensions {
			if !config.ValidDimensions[dim] {
				continue
			}
			rep, err := getOrInitReputation(ctx, actorID, dim, config, queryNowTs)
			if err != nil {
				continue
			}
			effectiveRep := applyDynamicDecay(rep, config, queryNowTs)
			score := effectiveRep.Alpha / (effectiveRep.Alpha + effectiveRep.Beta)
			ci := credibleInterval(effectiveRep.Alpha, effectiveRep.Beta)

			summary.Dimensions[dim] = DimensionScore{
				Score:          score,
				Alpha:          effectiveRep.Alpha,
				Beta:           effectiveRep.Beta,
				TotalEvents:    rep.TotalEvents,
				ConfidenceLow:  ci[0],
				ConfidenceHigh: ci[1],
			}
			totalRatings += rep.TotalEvents
		}

		summary.TotalRatings = totalRatings
		summary.GeneratedAt = queryNowTs
		report.ActorTrustScores[actorID] = summary
	}

	return report, nil
}

// GetActorTrustSummary retrieves an actor's reputation across all valid dimensions.
func (ic *IntegrationContract) GetActorTrustSummary(
	ctx contractapi.TransactionContextInterface,
	actorID string,
) (*ActorReputationSummary, error) {
	config, err := getConfig(ctx)
	if err != nil {
		return nil, err
	}

	queryNowTs := time.Now().Unix()
	summary := &ActorReputationSummary{
		ActorID:     actorID,
		Dimensions:  make(map[string]DimensionScore),
		GeneratedAt: queryNowTs,
	}

	totalRatings := 0

	for dim := range config.ValidDimensions {
		rep, err := getOrInitReputation(ctx, actorID, dim, config, queryNowTs)
		if err != nil {
			continue
		}
		effectiveRep := applyDynamicDecay(rep, config, queryNowTs)
		score := effectiveRep.Alpha / (effectiveRep.Alpha + effectiveRep.Beta)
		ci := credibleInterval(effectiveRep.Alpha, effectiveRep.Beta)

		summary.Dimensions[dim] = DimensionScore{
			Score:          score,
			Alpha:          effectiveRep.Alpha,
			Beta:           effectiveRep.Beta,
			TotalEvents:    rep.TotalEvents,
			ConfidenceLow:  ci[0],
			ConfidenceHigh: ci[1],
		}
		totalRatings += rep.TotalEvents
	}

	summary.TotalRatings = totalRatings

	return summary, nil
}

// GetLinkedRatingsForAsset retrieves all reputation ratings that are directly
// linked to provenance events for a given asset.
func (ic *IntegrationContract) GetLinkedRatingsForAsset(
	ctx contractapi.TransactionContextInterface,
	assetID string,
) ([]Rating, error) {
	assetJSON, err := ctx.GetStub().GetState(assetID)
	if err != nil || assetJSON == nil {
		return nil, fmt.Errorf("asset not found: %s", assetID)
	}

	var asset Asset
	if err := json.Unmarshal(assetJSON, &asset); err != nil {
		return nil, fmt.Errorf("failed to unmarshal asset: %v", err)
	}

	var ratings []Rating
	for _, txID := range asset.HistoryTxIDs {
		linkKey := fmt.Sprintf("PROV_REP_LINK:%s:%s", assetID, txID)
		linkJSON, err := ctx.GetStub().GetState(linkKey)
		if err != nil || linkJSON == nil {
			continue
		}

		var link ProvenanceRepLink
		if err := json.Unmarshal(linkJSON, &link); err != nil {
			continue
		}

		ratingJSON, err := ctx.GetStub().GetState(link.RatingID)
		if err != nil || ratingJSON == nil {
			continue
		}

		var rating Rating
		if err := json.Unmarshal(ratingJSON, &rating); err != nil {
			continue
		}

		ratings = append(ratings, rating)
	}

	return ratings, nil
}

// GetLinksForAsset returns the PROV_REP_LINK entries of an asset, read directly
// by key from the asset's history (used by ledger-walk verification).
func (ic *IntegrationContract) GetLinksForAsset(
	ctx contractapi.TransactionContextInterface,
	assetID string,
) ([]ProvenanceRepLink, error) {
	return getLinksForAsset(ctx, assetID)
}

func getLinksForAsset(
	ctx contractapi.TransactionContextInterface,
	assetID string,
) ([]ProvenanceRepLink, error) {
	assetJSON, err := ctx.GetStub().GetState(assetID)
	if err != nil || assetJSON == nil {
		return nil, fmt.Errorf("asset not found: %s", assetID)
	}
	var asset Asset
	if err := json.Unmarshal(assetJSON, &asset); err != nil {
		return nil, fmt.Errorf("failed to unmarshal asset: %v", err)
	}
	links := []ProvenanceRepLink{}
	for _, txID := range asset.HistoryTxIDs {
		linkJSON, err := ctx.GetStub().GetState(fmt.Sprintf("PROV_REP_LINK:%s:%s", assetID, txID))
		if err != nil || linkJSON == nil {
			continue
		}
		var link ProvenanceRepLink
		if err := json.Unmarshal(linkJSON, &link); err != nil {
			continue
		}
		links = append(links, link)
	}
	return links, nil
}

// GetSupplyChainMetrics returns system-wide aggregate statistics.
func (ic *IntegrationContract) GetSupplyChainMetrics(
	ctx contractapi.TransactionContextInterface,
) (*SupplyChainMetrics, error) {
	metrics := &SupplyChainMetrics{
		GeneratedAt: time.Now().Unix(),
	}

	repIterator, err := ctx.GetStub().GetStateByRange("REPUTATION:", "REPUTATION;")
	if err == nil {
		defer repIterator.Close()
		actorSet := make(map[string]bool)
		totalRatings := 0
		for repIterator.HasNext() {
			result, err := repIterator.Next()
			if err != nil {
				continue
			}
			var rep Reputation
			if err := json.Unmarshal(result.Value, &rep); err != nil {
				continue
			}
			actorSet[rep.ActorID] = true
			totalRatings += rep.TotalEvents
		}
		metrics.ActiveActors = len(actorSet)
		metrics.TotalRatings = totalRatings
	}

	disputeIterator, err := ctx.GetStub().GetStateByRange("DISPUTE:", "DISPUTE;")
	if err == nil {
		defer disputeIterator.Close()
		for disputeIterator.HasNext() {
			if _, err := disputeIterator.Next(); err == nil {
				metrics.TotalDisputes++
			}
		}
	}

	linkIterator, err := ctx.GetStub().GetStateByRange("PROV_REP_LINK:", "PROV_REP_LINK;")
	if err == nil {
		defer linkIterator.Close()
		for linkIterator.HasNext() {
			if _, err := linkIterator.Next(); err == nil {
				metrics.LinkedEvents++
			}
		}
	}

	return metrics, nil
}

// ============================================================================
// BUFFERED INTEGRATION — provenance atomic + reputation deferred
// ============================================================================

// RecordProvenanceWithBufferedReputation is a high-throughput variant of
// RecordProvenanceWithReputation. The provenance event is written atomically in
// the same transaction, but the rating is written to the PendingRating buffer
// (a unique key per txID) instead of the REPUTATION hot key, deferring score
// visibility until FlushRatings(actorID, dimension) is called.
func (ic *IntegrationContract) RecordProvenanceWithBufferedReputation(
	ctx contractapi.TransactionContextInterface,
	assetID string,
	eventType string,
	offChainDataHash string,
	ratedActorID string,
	ratingValueStr string,
	dimension string,
	evidenceHash string,
) (string, error) {
	ratingValue, err := strconv.ParseFloat(ratingValueStr, 64)
	if err != nil || ratingValue < 0 || ratingValue > 1 {
		return "", fmt.Errorf("invalid ratingValue: must be in [0, 1]")
	}

	prov, err := recordBridgeProvenance(ctx, assetID, eventType, offChainDataHash, ratedActorID, ratingValue)
	if err != nil {
		return "", err
	}

	config, err := getConfig(ctx)
	if err != nil {
		return "", err
	}
	callerID, err := validateBridgeRater(ctx, config, eventType, ratedActorID, dimension)
	if err != nil {
		return "", err
	}

	callerStake, err := getOrInitStake(ctx, callerID, prov.Timestamp)
	if err != nil {
		return "", fmt.Errorf("failed to get caller stake: %v", err)
	}
	if callerStake.Balance < config.MinStakeRequired {
		return "", fmt.Errorf("caller has insufficient stake: have %.2f, require %.2f",
			callerStake.Balance, config.MinStakeRequired)
	}

	rc := &ReputationContract{}
	weight, err := rc.calculateRaterWeight(ctx, callerID, dimension, prov.Timestamp)
	if err != nil {
		return "", fmt.Errorf("failed to calculate rater weight: %v", err)
	}

	pending := PendingRating{
		PendingID:  prov.TxID,
		ActorID:    ratedActorID,
		Dimension:  dimension,
		Value:      ratingValue,
		Weight:     weight,
		RaterID:    callerID,
		Timestamp:  prov.Timestamp,
		SourceTxID: prov.TxID,
	}
	pendingJSON, err := json.Marshal(pending)
	if err != nil {
		return "", fmt.Errorf("failed to marshal pending rating: %v", err)
	}

	bufKey := fmt.Sprintf("PENDING_RATING:%s:%s:%s", ratedActorID, dimension, prov.TxID)
	if err := ctx.GetStub().PutState(bufKey, pendingJSON); err != nil {
		return "", fmt.Errorf("failed to store pending rating: %v", err)
	}

	// Link with the pending key ID; it resolves to the final rating after flush.
	if err := writeBridgeLink(ctx, assetID, prov, prov.TxID, ratedActorID); err != nil {
		return "", err
	}

	payload := map[string]interface{}{
		"assetId": assetID, "eventType": eventType,
		"lifecycleStage": prov.LifecycleStage, "ratedActorId": ratedActorID,
		"pendingKey": prov.TxID, "ratingValue": ratingValue, "dimension": dimension,
		"txId": prov.TxID, "buffered": true,
	}
	payloadJSON, _ := json.Marshal(payload)
	ctx.GetStub().SetEvent("ProvenanceWithBufferedReputation", payloadJSON)

	return prov.TxID, nil
}
