//go:build icrep

package main

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
	"github.com/hyperledger/fabric-protos-go-apiv2/peer"
	"google.golang.org/protobuf/proto"
)

// BridgeRepContract exposes the reputation half of the bridge to the icprov
// chaincode. Its functions run the same code as the unified binary
// (applyBridgeRating, checkAuthorization).
type BridgeRepContract struct {
	contractapi.Contract
}

// assertInvokedVia rejects a call unless the transaction's top-level proposal
// targets the named chaincode. Without it, a client could call
// ApplyBridgeRating directly and create a rating with no provenance event.
func assertInvokedVia(ctx contractapi.TransactionContextInterface, chaincode string) error {
	sp, err := ctx.GetStub().GetSignedProposal()
	if err != nil || sp == nil {
		return fmt.Errorf("cannot read signed proposal: %v", err)
	}
	var prop peer.Proposal
	if err := proto.Unmarshal(sp.ProposalBytes, &prop); err != nil {
		return fmt.Errorf("cannot decode proposal: %v", err)
	}
	var payload peer.ChaincodeProposalPayload
	if err := proto.Unmarshal(prop.Payload, &payload); err != nil {
		return fmt.Errorf("cannot decode proposal payload: %v", err)
	}
	var spec peer.ChaincodeInvocationSpec
	if err := proto.Unmarshal(payload.Input, &spec); err != nil {
		return fmt.Errorf("cannot decode invocation spec: %v", err)
	}
	name := ""
	if spec.ChaincodeSpec != nil && spec.ChaincodeSpec.ChaincodeId != nil {
		name = spec.ChaincodeSpec.ChaincodeId.Name
	}
	if name != chaincode {
		return fmt.Errorf("unauthorized: bridge functions may only be invoked through %s (top-level chaincode is %q)",
			chaincode, name)
	}
	return nil
}

// ApplyBridgeRating performs the reputation half of a bridge invocation and
// returns the rating ID.
func (b *BridgeRepContract) ApplyBridgeRating(
	ctx contractapi.TransactionContextInterface,
	assetID string,
	eventType string,
	ratedActorID string,
	ratingValueStr string,
	dimension string,
	evidenceHash string,
) (string, error) {
	if err := assertInvokedVia(ctx, icProvChaincode); err != nil {
		return "", err
	}
	ratingValue, err := strconv.ParseFloat(ratingValueStr, 64)
	if err != nil || ratingValue < 0 || ratingValue > 1 {
		return "", fmt.Errorf("invalid ratingValue: must be in [0, 1]")
	}
	return applyBridgeRating(ctx, assetID, eventType, ratedActorID, ratingValue, dimension, evidenceHash)
}

// EvaluateGate checks an authorization request against the gate and returns
// the decision as JSON, or an error if the actor is refused.
func (b *BridgeRepContract) EvaluateGate(
	ctx contractapi.TransactionContextInterface,
	activityType string,
	actorID string,
) (string, error) {
	if err := assertInvokedVia(ctx, icProvChaincode); err != nil {
		return "", err
	}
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
	out, err := json.Marshal(dec)
	if err != nil {
		return "", fmt.Errorf("failed to marshal decision: %v", err)
	}
	return string(out), nil
}
