//go:build icrep

package main

import (
	"fmt"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// Reputation chaincode of the InvokeChaincode arrangement (build tag icrep).
// It holds configuration, stakes, ratings, accumulators, gates, the actor
// registry and the mapping policy in its own namespace.
func main() {
	chaincode, err := contractapi.NewChaincode(
		new(ReputationContract),
		new(BridgeRepContract),
	)
	if err != nil {
		fmt.Printf("Error creating icrep chaincode: %v\n", err)
		return
	}
	if err := chaincode.Start(); err != nil {
		fmt.Printf("Error starting icrep chaincode: %v\n", err)
	}
}
