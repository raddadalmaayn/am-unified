//go:build icprov

package main

import (
	"fmt"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// Provenance chaincode of the InvokeChaincode arrangement (build tag icprov).
// It holds assets, provenance events and link entries in its own namespace and
// obtains the reputation half of each bridge invocation from the icrep
// chaincode through a same-channel InvokeChaincode call.
func main() {
	chaincode, err := contractapi.NewChaincode(
		new(ProvenanceContract),
		&ICIntegrationContract{Contract: contractapi.Contract{Name: "IntegrationContract"}},
	)
	if err != nil {
		fmt.Printf("Error creating icprov chaincode: %v\n", err)
		return
	}
	if err := chaincode.Start(); err != nil {
		fmt.Printf("Error starting icprov chaincode: %v\n", err)
	}
}
