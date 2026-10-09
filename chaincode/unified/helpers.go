package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// getTxNow returns the transaction timestamp as Unix epoch seconds.
// Use this in all state-writing paths instead of time.Now().Unix() to
// guarantee deterministic results across endorsing peers.
func getTxNow(ctx contractapi.TransactionContextInterface) (int64, error) {
	txTs, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return 0, fmt.Errorf("failed to get tx timestamp: %w", err)
	}
	return txTs.GetSeconds(), nil
}

// ============================================================================
// LIFECYCLE HELPERS
// ============================================================================

// requiredPredecessorStage maps a lifecycle event type to the asset stage that
// must already be recorded before that event is legal. An event type absent
// from this map is unconstrained. MATERIAL_CERTIFICATION is the genesis event,
// so its requirement is the empty stage of an asset that does not yet exist.
var requiredPredecessorStage = map[string]string{
	"MATERIAL_CERTIFICATION": "",
	"PRINT_JOB":              "MATERIAL_CERTIFIED",
	"INSPECTION":             "PRINT_COMPLETE",
	"CERTIFICATION":          "INSPECTION_PASSED",
}

// lifecycleStageNames are the stages the constrained events produce. An
// unconstrained event sets the asset stage to its own event string, so an
// event string equal to one of these names would move the asset into a
// constrained stage without the constrained event (for example, recording an
// event named INSPECTION_PASSED would permit CERTIFICATION without an
// INSPECTION). Such event strings are therefore rejected on every path.
var lifecycleStageNames = map[string]bool{
	"MATERIAL_CERTIFIED":   true,
	"PRINT_COMPLETE":       true,
	"INSPECTION_PASSED":    true,
	"INSPECTION_FAILED":    true,
	"CERTIFIED":            true,
	"CERTIFICATION_FAILED": true,
}

// assertLifecyclePredecessor reports whether eventType may legally follow
// currentStage. currentStage is supplied by the caller from an asset it has
// already loaded, so this performs no ledger read of its own; pass "" for an
// asset that does not exist yet.
func assertLifecyclePredecessor(eventType, currentStage string) error {
	required, constrained := requiredPredecessorStage[eventType]
	if !constrained || currentStage == required {
		return nil
	}
	if required == "" {
		return fmt.Errorf(
			"invalid lifecycle transition: %s is a genesis event and requires an asset that does not yet exist, current stage is %s",
			eventType, currentStage)
	}
	if currentStage == "" {
		return fmt.Errorf(
			"invalid lifecycle transition: %s requires stage %s, asset does not exist",
			eventType, required)
	}
	return fmt.Errorf(
		"invalid lifecycle transition: %s requires stage %s, current stage is %s",
		eventType, required, currentStage)
}

// assertEventTypeAllowed rejects event strings that cannot be recorded as
// lifecycle events: the empty string, and any string equal to a lifecycle
// stage name (see lifecycleStageNames).
func assertEventTypeAllowed(eventType string) error {
	if strings.TrimSpace(eventType) == "" {
		return fmt.Errorf("invalid event type: empty")
	}
	if lifecycleStageNames[eventType] {
		return fmt.Errorf(
			"invalid event type: %s is a lifecycle stage name and cannot be recorded as an event", eventType)
	}
	return nil
}

// ============================================================================
// AUTHORIZATION EVENT TYPES
// ============================================================================

// defaultAuthorizationEventTypes are the event types that authorize a future
// activity rather than record one that has already happened. Only these can
// carry a reputation gate, and none of them carries an outcome or a rating.
var defaultAuthorizationEventTypes = map[string]bool{
	"PRINT_JOB_START": true,
	"PART_RELEASE":    true,
}

// authorizationEventTypes returns the configured authorization event types,
// falling back to the defaults for a configuration written before the field
// existed.
func authorizationEventTypes(config *SystemConfig) map[string]bool {
	if config != nil && config.AuthorizationEventTypes != nil {
		return config.AuthorizationEventTypes
	}
	return defaultAuthorizationEventTypes
}

func isAuthorizationEvent(config *SystemConfig, eventType string) bool {
	return authorizationEventTypes(config)[eventType]
}

// ============================================================================
// IDENTITY HELPERS
// ============================================================================

// callerIdentity returns the key under which the invoking identity's stake,
// rater record and roles are stored, together with its MSP ID and subject CN.
//
// The key is "<MSPID>/<subject CN>". A subject CN is unique only within the
// issuing CA, and every organization operates its own CA, so a CN alone does
// not identify a client: Org1's "user1" and Org2's "user1" are different
// identities. Qualifying the CN with the MSP ID, which Fabric derives from the
// certificate chain, makes the key unforgeable by another organization.
func callerIdentity(ctx contractapi.TransactionContextInterface) (key, mspID, cn string, err error) {
	ci := ctx.GetClientIdentity()
	mspID, err = ci.GetMSPID()
	if err != nil {
		return "", "", "", fmt.Errorf("failed to get caller MSP ID: %v", err)
	}
	cert, err := ci.GetX509Certificate()
	if err != nil || cert == nil {
		return "", "", "", fmt.Errorf("failed to get caller certificate: %v", err)
	}
	cn = cert.Subject.CommonName
	if cn == "" {
		return "", "", "", fmt.Errorf("caller certificate has no common name")
	}
	return mspID + "/" + cn, mspID, cn, nil
}

// callerIsOrgAdmin reports whether the invoking certificate carries the Fabric
// NodeOU "admin" role, i.e. it is an administrator of its own organization.
func callerIsOrgAdmin(ctx contractapi.TransactionContextInterface) bool {
	cert, err := ctx.GetClientIdentity().GetX509Certificate()
	if err != nil || cert == nil {
		return false
	}
	for _, ou := range cert.Subject.OrganizationalUnit {
		if ou == "admin" {
			return true
		}
	}
	return false
}

// isAdmin checks whether the invoking identity holds the chaincode admin role.
func isAdmin(ctx contractapi.TransactionContextInterface) bool {
	key, _, _, err := callerIdentity(ctx)
	if err != nil {
		return false
	}

	adminListJSON, err := ctx.GetStub().GetState("ADMIN_LIST")
	if err != nil {
		// Fail closed on ledger read errors — do not grant admin on transient failures
		return false
	}
	if adminListJSON == nil {
		// Bootstrap: if no admin list exists yet, the caller becomes admin
		// (closed by InitConfig seeding ADMIN_LIST on first call)
		return true
	}

	var admins map[string]bool
	if err := json.Unmarshal(adminListJSON, &admins); err != nil {
		return false
	}

	return admins[key]
}

// isArbitrator checks whether the invoking identity holds the arbitrator role.
func isArbitrator(ctx contractapi.TransactionContextInterface) bool {
	key, _, _, err := callerIdentity(ctx)
	if err != nil {
		return false
	}

	arbitratorListJSON, err := ctx.GetStub().GetState("ARBITRATOR_LIST")
	if err != nil || arbitratorListJSON == nil {
		return false
	}

	var arbitrators map[string]bool
	if err := json.Unmarshal(arbitratorListJSON, &arbitrators); err != nil {
		return false
	}

	return arbitrators[key]
}

// ============================================================================
// ACTOR REGISTRY AND MAPPING POLICY
// ============================================================================

// validActorRoles are the supply-chain roles an actor label can be bound to.
var validActorRoles = map[string]bool{
	"supplier":     true,
	"manufacturer": true,
	"logistics":    true,
	"inspector":    true,
	"regulator":    true,
	"customer":     true,
}

// getActor returns the registry record binding an actor label to an MSP and
// role, or nil if the label is not registered.
func getActor(ctx contractapi.TransactionContextInterface, label string) (*ActorRecord, error) {
	raw, err := ctx.GetStub().GetState("ACTOR:" + label)
	if err != nil {
		return nil, fmt.Errorf("failed to read actor registry: %v", err)
	}
	if raw == nil {
		return nil, nil
	}
	var rec ActorRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return nil, fmt.Errorf("failed to unmarshal actor record: %v", err)
	}
	return &rec, nil
}

// mspHasRole reports whether the MSP has registered at least one actor with role.
func mspHasRole(ctx contractapi.TransactionContextInterface, mspID, role string) (bool, error) {
	raw, err := ctx.GetStub().GetState(fmt.Sprintf("MSP_ROLE:%s:%s", mspID, role))
	if err != nil {
		return false, fmt.Errorf("failed to read MSP role index: %v", err)
	}
	return raw != nil, nil
}

// getMappingRule returns the mapping rule for an event type, or nil if none.
func getMappingRule(ctx contractapi.TransactionContextInterface, eventType string) (*MappingRule, error) {
	raw, err := ctx.GetStub().GetState("MAP_RULE:" + eventType)
	if err != nil {
		return nil, fmt.Errorf("failed to read mapping rule: %v", err)
	}
	if raw == nil {
		return nil, nil
	}
	var rule MappingRule
	if err := json.Unmarshal(raw, &rule); err != nil {
		return nil, fmt.Errorf("failed to unmarshal mapping rule: %v", err)
	}
	return &rule, nil
}

// assertNotSelfRating applies the identity-level self-rating guard, which holds
// whether or not the mapping policy is enforced: a label may not name the
// caller's own identity key or bare CN.
func assertNotSelfRating(callerKey, callerCN, label string) error {
	if label == callerKey || label == callerCN {
		return fmt.Errorf("self-rating is not allowed: caller %s cannot rate %s", callerKey, label)
	}
	return nil
}

// assertCounterparty applies the organization-level guard used when the
// mapping policy is enforced: the rated label must be registered, and the
// submitting organization must not be the rated actor's organization.
func assertCounterparty(ctx contractapi.TransactionContextInterface, callerMSP, label string) (*ActorRecord, error) {
	actor, err := getActor(ctx, label)
	if err != nil {
		return nil, err
	}
	if actor == nil {
		return nil, fmt.Errorf("mapping policy: rated actor %s is not registered", label)
	}
	if actor.MSPID == callerMSP {
		return nil, fmt.Errorf(
			"mapping policy: %s cannot rate %s, which belongs to the same organization", callerMSP, label)
	}
	return actor, nil
}

// ============================================================================
// SYSTEM CONFIG HELPERS
// ============================================================================

// getConfig loads the system configuration from the ledger.
func getConfig(ctx contractapi.TransactionContextInterface) (*SystemConfig, error) {
	configJSON, err := ctx.GetStub().GetState("SYSTEM_CONFIG")
	if err != nil {
		return nil, fmt.Errorf("failed to read config: %v", err)
	}
	if configJSON == nil {
		return nil, fmt.Errorf("system not initialized: call InitConfig first")
	}

	var config SystemConfig
	if err := json.Unmarshal(configJSON, &config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %v", err)
	}

	return &config, nil
}

// validateConfig ensures all config values are within acceptable ranges.
func validateConfig(config *SystemConfig) error {
	if config.MinStakeRequired < 0 {
		return fmt.Errorf("minStakeRequired must be non-negative")
	}
	if config.DisputeCost < 0 {
		return fmt.Errorf("disputeCost must be non-negative")
	}
	if config.SlashPercentage < 0 || config.SlashPercentage > 1 {
		return fmt.Errorf("slashPercentage must be between 0 and 1")
	}
	if config.DecayRate <= 0 || config.DecayRate > 1 {
		return fmt.Errorf("decayRate must be between 0 (exclusive) and 1")
	}
	if config.DecayPeriod <= 0 {
		return fmt.Errorf("decayPeriod must be positive")
	}
	if config.InitialAlpha <= 0 || config.InitialBeta <= 0 {
		return fmt.Errorf("initialAlpha and initialBeta must be positive")
	}
	if config.MinRaterWeight <= 0 || config.MaxRaterWeight <= 0 {
		return fmt.Errorf("rater weights must be positive")
	}
	if config.MinRaterWeight >= config.MaxRaterWeight {
		return fmt.Errorf("minRaterWeight must be less than maxRaterWeight")
	}
	for et := range config.AuthorizationEventTypes {
		if _, constrained := requiredPredecessorStage[et]; constrained || lifecycleStageNames[et] {
			return fmt.Errorf("authorization event type %s collides with a lifecycle event or stage", et)
		}
	}
	return nil
}

// ============================================================================
// REPUTATION STATE HELPERS
// ============================================================================

// getOrInitReputation loads an existing reputation record or creates a fresh one.
// nowTs must be the transaction timestamp (from getTxNow) in write paths, or
// time.Now().Unix() in read-only query paths.
func getOrInitReputation(
	ctx contractapi.TransactionContextInterface,
	actorID string,
	dimension string,
	config *SystemConfig,
	nowTs int64,
) (*Reputation, error) {
	repKey := fmt.Sprintf("REPUTATION:%s:%s", actorID, dimension)
	repJSON, err := ctx.GetStub().GetState(repKey)
	if err != nil {
		return nil, fmt.Errorf("failed to read reputation: %v", err)
	}

	if repJSON != nil {
		var rep Reputation
		if err := json.Unmarshal(repJSON, &rep); err != nil {
			return nil, fmt.Errorf("failed to unmarshal reputation: %v", err)
		}
		return &rep, nil
	}

	// Initialize with uninformative Beta(α₀, β₀) prior
	return &Reputation{
		ActorID:     actorID,
		Dimension:   dimension,
		Alpha:       config.InitialAlpha,
		Beta:        config.InitialBeta,
		TotalEvents: 0,
		LastTs:      nowTs,
	}, nil
}

// getOrInitStake loads an existing stake or creates an empty one.
// nowTs must be the transaction timestamp in write paths.
func getOrInitStake(
	ctx contractapi.TransactionContextInterface,
	actorID string,
	nowTs int64,
) (*Stake, error) {
	stakeKey := fmt.Sprintf("STAKE:%s", actorID)
	stakeJSON, err := ctx.GetStub().GetState(stakeKey)
	if err != nil {
		return nil, fmt.Errorf("failed to read stake: %v", err)
	}

	if stakeJSON != nil {
		var stake Stake
		if err := json.Unmarshal(stakeJSON, &stake); err != nil {
			return nil, fmt.Errorf("failed to unmarshal stake: %v", err)
		}
		return &stake, nil
	}

	return &Stake{
		ActorID:   actorID,
		Balance:   0,
		Locked:    0,
		UpdatedAt: nowTs,
	}, nil
}

// ============================================================================
// REPUTATION MATH HELPERS
// ============================================================================

// applyRatingToAccumulator applies one weighted rating to the stored Beta
// accumulator: α ← α + w·v and β ← β + w·(1−v). This is the update of the
// Beta reputation system of Jøsang and Ismail; for a binary outcome it adds w
// to exactly one parameter.
func applyRatingToAccumulator(rep *Reputation, value, weight float64) {
	rep.Alpha += weight * value
	rep.Beta += weight * (1.0 - value)
}

// reverseRatingOnAccumulator removes one weighted rating, flooring each
// parameter at the prior so that a reversal can never leave less evidence than
// the prior encodes.
func reverseRatingOnAccumulator(rep *Reputation, value, weight float64, config *SystemConfig) {
	rep.Alpha -= weight * value
	rep.Beta -= weight * (1.0 - value)
	if rep.Alpha < config.InitialAlpha {
		rep.Alpha = config.InitialAlpha
	}
	if rep.Beta < config.InitialBeta {
		rep.Beta = config.InitialBeta
	}
}

// applyDynamicDecay applies exponential time-decay to a reputation record,
// pulling the score back toward the uninformative prior as time passes.
// nowTs must be the transaction timestamp (getTxNow) in write paths, or
// time.Now().Unix() in read-only query paths.
func applyDynamicDecay(rep *Reputation, config *SystemConfig, nowTs int64) *Reputation {
	if rep.LastTs == 0 {
		return rep
	}

	elapsed := float64(nowTs-rep.LastTs) / config.DecayPeriod
	if elapsed <= 0 {
		return rep
	}

	decayFactor := detPow(config.DecayRate, elapsed)

	// Decay toward the prior (InitialAlpha, InitialBeta)
	effectiveRep := &Reputation{
		ActorID:     rep.ActorID,
		Dimension:   rep.Dimension,
		Alpha:       config.InitialAlpha + (rep.Alpha-config.InitialAlpha)*decayFactor,
		Beta:        config.InitialBeta + (rep.Beta-config.InitialBeta)*decayFactor,
		TotalEvents: rep.TotalEvents,
		LastTs:      rep.LastTs,
	}

	// Floor at the prior to prevent negative values
	if effectiveRep.Alpha < config.InitialAlpha {
		effectiveRep.Alpha = config.InitialAlpha
	}
	if effectiveRep.Beta < config.InitialBeta {
		effectiveRep.Beta = config.InitialBeta
	}

	return effectiveRep
}

// credibleInterval returns the equal-tailed 95% credible interval of the
// Beta(alpha, beta) posterior. alpha and beta are the decayed, weighted
// accumulators, so the interval describes the evidence the contract holds
// about the actor rather than a binomial sample of known size.
func credibleInterval(alpha, beta float64) [2]float64 {
	return betaCredibleInterval(alpha, beta, 0.95)
}

// clampUnit keeps a score inside [0, 1]; used only for reporting.
func clampUnit(x float64) float64 {
	return math.Max(0, math.Min(1, x))
}

// ============================================================================
// ID GENERATION HELPERS
// ============================================================================

// generateRatingID creates a rating key that is unique per transaction. The
// transaction ID is part of the hash: without it, two ratings by the same rater
// for the same actor and dimension within one second produced the same key and
// the second silently overwrote the first.
func generateRatingID(raterID, actorID, dimension string, timestamp int64, txID string) string {
	data := fmt.Sprintf("%s:%s:%s:%d:%s", raterID, actorID, dimension, timestamp, txID)
	hash := sha256.Sum256([]byte(data))
	return fmt.Sprintf("RATING:%x", hash[:16])
}

// generateDisputeID creates a dispute key that is unique per transaction.
func generateDisputeID(ratingID, initiatorID string, timestamp int64, txID string) string {
	data := fmt.Sprintf("%s:%s:%d:%s", ratingID, initiatorID, timestamp, txID)
	hash := sha256.Sum256([]byte(data))
	return fmt.Sprintf("DISPUTE:%x", hash[:16])
}
