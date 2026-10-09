//go:build icprov

package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// ICIntegrationContract is the bridge of the InvokeChaincode arrangement. It
// runs the same provenance and link code as the unified binary in this
// namespace and obtains the reputation half from icrep in the same transaction.
type ICIntegrationContract struct {
	contractapi.Contract
}

// invokeRep calls a BridgeRepContract function on icrep. A callee error does
// not by itself abort the caller, so a non-OK status must be returned as an
// error here; otherwise this namespace's writes would commit without the
// reputation half.
func invokeRep(ctx contractapi.TransactionContextInterface, fn string, args ...string) (string, error) {
	argv := make([][]byte, 0, len(args)+1)
	argv = append(argv, []byte("BridgeRepContract:"+fn))
	for _, a := range args {
		argv = append(argv, []byte(a))
	}
	resp := ctx.GetStub().InvokeChaincode(icRepChaincode, argv, "")
	if resp.Status != shim.OK {
		return "", fmt.Errorf("%s:%s failed: %s", icRepChaincode, fn, resp.Message)
	}
	return strings.Trim(string(resp.Payload), "\""), nil
}

// RecordProvenanceWithReputation has the same signature and effect as the
// unified bridge, with the reputation half executed by icrep.
func (c *ICIntegrationContract) RecordProvenanceWithReputation(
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

	ratingID, err := invokeRep(ctx, "ApplyBridgeRating",
		assetID, eventType, ratedActorID, ratingValueStr, dimension, evidenceHash)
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

// AuthorizeActivity has the same effect as the unified function, with the gate
// evaluated by icrep.
func (c *ICIntegrationContract) AuthorizeActivity(
	ctx contractapi.TransactionContextInterface,
	assetID string,
	activityType string,
	actorID string,
	offChainDataHash string,
) (string, error) {
	raw, err := invokeRep(ctx, "EvaluateGate", activityType, actorID)
	if err != nil {
		return "", err
	}
	var dec gateDecision
	if err := json.Unmarshal([]byte(strings.ReplaceAll(raw, `\"`, `"`)), &dec); err != nil {
		return "", fmt.Errorf("failed to decode gate decision: %v", err)
	}
	return recordAuthorizationEvent(ctx, assetID, activityType, actorID, offChainDataHash, &dec)
}

// GetLinksForAsset returns the link entries of an asset from this namespace.
func (c *ICIntegrationContract) GetLinksForAsset(
	ctx contractapi.TransactionContextInterface,
	assetID string,
) ([]ProvenanceRepLink, error) {
	return getLinksForAsset(ctx, assetID)
}
