package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// ============================================================================
// ACTOR REGISTRY, MAPPING POLICY AND AUTHORIZATION EVENT TYPES
// ============================================================================

// identityKeyArg validates an identity key passed as an argument to a role
// function. Keys have the form "<MSPID>/<subject CN>" (see callerIdentity).
func identityKeyArg(id string) (string, error) {
	id = strings.TrimSpace(id)
	parts := strings.SplitN(id, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("invalid identity %q: expected <MSPID>/<common name>", id)
	}
	return id, nil
}

// RegisterActor binds an actor label to the caller's organization and a
// supply-chain role. Only an administrator of the caller's organization (Fabric
// NodeOU "admin") can register, and a label already bound to another
// organization cannot be taken over. Labels may not contain "/", so they can
// never coincide with an identity key.
func (rc *ReputationContract) RegisterActor(
	ctx contractapi.TransactionContextInterface,
	label string,
	role string,
) error {
	label = strings.TrimSpace(label)
	if label == "" || strings.Contains(label, "/") {
		return fmt.Errorf("invalid actor label %q: must be non-empty and contain no '/'", label)
	}
	if !validActorRoles[role] {
		return fmt.Errorf("invalid role %q", role)
	}
	callerKey, callerMSP, _, err := callerIdentity(ctx)
	if err != nil {
		return err
	}
	if !callerIsOrgAdmin(ctx) {
		return fmt.Errorf("unauthorized: only an administrator of %s can register actors", callerMSP)
	}

	existing, err := getActor(ctx, label)
	if err != nil {
		return err
	}
	if existing != nil && existing.MSPID != callerMSP {
		return fmt.Errorf("actor %s is registered to %s and cannot be re-bound by %s",
			label, existing.MSPID, callerMSP)
	}

	nowTs, err := getTxNow(ctx)
	if err != nil {
		return err
	}
	rec := ActorRecord{
		Label:        label,
		MSPID:        callerMSP,
		Role:         role,
		RegisteredBy: callerKey,
		RegisteredAt: nowTs,
		TxID:         ctx.GetStub().GetTxID(),
	}
	recJSON, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("failed to marshal actor record: %v", err)
	}
	if err := ctx.GetStub().PutState("ACTOR:"+label, recJSON); err != nil {
		return fmt.Errorf("failed to store actor record: %v", err)
	}
	if err := ctx.GetStub().PutState(fmt.Sprintf("MSP_ROLE:%s:%s", callerMSP, role), []byte("1")); err != nil {
		return fmt.Errorf("failed to store MSP role index: %v", err)
	}
	ctx.GetStub().SetEvent("ActorRegistered", recJSON)
	return nil
}

// GetActor returns the registry record for an actor label.
func (rc *ReputationContract) GetActor(
	ctx contractapi.TransactionContextInterface,
	label string,
) (*ActorRecord, error) {
	rec, err := getActor(ctx, label)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, fmt.Errorf("actor %s is not registered", label)
	}
	return rec, nil
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// SetMappingRule installs one rule of the provenance-to-reputation mapping
// policy (admin only): an event of eventType rates an actor of ratedRole in one
// of the listed dimensions, and may be submitted only by an organization that
// holds one of submitterRoles.
func (rc *ReputationContract) SetMappingRule(
	ctx contractapi.TransactionContextInterface,
	eventType string,
	ratedRole string,
	dimensionsCSV string,
	submitterRolesCSV string,
) error {
	if !isAdmin(ctx) {
		return fmt.Errorf("unauthorized: admin role required")
	}
	if err := assertEventTypeAllowed(eventType); err != nil {
		return err
	}
	config, err := getConfig(ctx)
	if err != nil {
		return err
	}
	if isAuthorizationEvent(config, eventType) {
		return fmt.Errorf("%s is an authorization event type and carries no rating", eventType)
	}
	if !validActorRoles[ratedRole] {
		return fmt.Errorf("invalid rated role %q", ratedRole)
	}
	dims := splitCSV(dimensionsCSV)
	if len(dims) == 0 {
		return fmt.Errorf("at least one dimension is required")
	}
	for _, d := range dims {
		if !config.ValidDimensions[d] {
			return fmt.Errorf("unknown dimension: %s", d)
		}
	}
	roles := splitCSV(submitterRolesCSV)
	if len(roles) == 0 {
		return fmt.Errorf("at least one submitter role is required")
	}
	for _, r := range roles {
		if !validActorRoles[r] {
			return fmt.Errorf("invalid submitter role %q", r)
		}
		if r == ratedRole {
			return fmt.Errorf("submitter role %s equals the rated role", r)
		}
	}
	nowTs, err := getTxNow(ctx)
	if err != nil {
		return err
	}
	rule := MappingRule{
		EventType:      eventType,
		RatedRole:      ratedRole,
		Dimensions:     dims,
		SubmitterRoles: roles,
		UpdatedAt:      nowTs,
	}
	ruleJSON, err := json.Marshal(rule)
	if err != nil {
		return fmt.Errorf("failed to marshal mapping rule: %v", err)
	}
	if err := ctx.GetStub().PutState("MAP_RULE:"+eventType, ruleJSON); err != nil {
		return fmt.Errorf("failed to store mapping rule: %v", err)
	}
	ctx.GetStub().SetEvent("MappingRuleSet", ruleJSON)
	return nil
}

// GetMappingRule returns the mapping rule for an event type.
func (rc *ReputationContract) GetMappingRule(
	ctx contractapi.TransactionContextInterface,
	eventType string,
) (*MappingRule, error) {
	rule, err := getMappingRule(ctx, eventType)
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return nil, fmt.Errorf("no mapping rule for %s", eventType)
	}
	return rule, nil
}

// SetMappingEnforcement switches enforcement of the mapping policy (admin
// only). The change is a ledger write, so every switch is auditable.
func (rc *ReputationContract) SetMappingEnforcement(
	ctx contractapi.TransactionContextInterface,
	enabledStr string,
) error {
	if !isAdmin(ctx) {
		return fmt.Errorf("unauthorized: admin role required")
	}
	if enabledStr != "true" && enabledStr != "false" {
		return fmt.Errorf("enabled must be \"true\" or \"false\"")
	}
	return rc.mutateConfig(ctx, func(c *SystemConfig) { c.EnforceMappingPolicy = enabledStr == "true" })
}

// SetAuthorizationEventTypes replaces the set of authorization event types
// (admin only). Existing gates on removed types stop taking effect.
func (rc *ReputationContract) SetAuthorizationEventTypes(
	ctx contractapi.TransactionContextInterface,
	eventTypesCSV string,
) error {
	if !isAdmin(ctx) {
		return fmt.Errorf("unauthorized: admin role required")
	}
	types := map[string]bool{}
	for _, et := range splitCSV(eventTypesCSV) {
		if err := assertEventTypeAllowed(et); err != nil {
			return err
		}
		if _, constrained := requiredPredecessorStage[et]; constrained {
			return fmt.Errorf("%s records an outcome and cannot be an authorization event type", et)
		}
		types[et] = true
	}
	if len(types) == 0 {
		return fmt.Errorf("at least one authorization event type is required")
	}
	return rc.mutateConfig(ctx, func(c *SystemConfig) { c.AuthorizationEventTypes = types })
}

// mutateConfig applies f to the stored configuration and persists it.
func (rc *ReputationContract) mutateConfig(
	ctx contractapi.TransactionContextInterface,
	f func(*SystemConfig),
) error {
	config, err := getConfig(ctx)
	if err != nil {
		return err
	}
	nowTs, err := getTxNow(ctx)
	if err != nil {
		return err
	}
	f(config)
	if err := validateConfig(config); err != nil {
		return fmt.Errorf("invalid configuration: %v", err)
	}
	config.Version++
	config.LastUpdated = nowTs
	configJSON, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %v", err)
	}
	if err := ctx.GetStub().PutState("SYSTEM_CONFIG", configJSON); err != nil {
		return fmt.Errorf("failed to store config: %v", err)
	}
	ctx.GetStub().SetEvent("ConfigUpdated", configJSON)
	return nil
}
