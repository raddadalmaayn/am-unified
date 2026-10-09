package main

import (
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/hyperledger/fabric-chaincode-go/v2/pkg/cid"
	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
	"github.com/hyperledger/fabric-protos-go-apiv2/ledger/queryresult"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ============================================================================
// Test doubles: a transactional in-memory stub and an X.509 client identity.
// GetState reads committed state only, as Fabric does; writes are buffered and
// committed only when the invoked function returns without error.
// ============================================================================

type fakeStub struct {
	shim.ChaincodeStubInterface
	committed map[string][]byte
	pending   map[string][]byte
	deleted   map[string]bool
	txID      string
	txSeconds int64
	failKeys  map[string]bool // GetState returns an error for these keys
}

func newFakeStub() *fakeStub {
	return &fakeStub{committed: map[string][]byte{}, failKeys: map[string]bool{}}
}

func (s *fakeStub) begin(txID string, seconds int64) {
	s.txID, s.txSeconds = txID, seconds
	s.pending, s.deleted = map[string][]byte{}, map[string]bool{}
}

func (s *fakeStub) commit() {
	for k := range s.deleted {
		delete(s.committed, k)
	}
	for k, v := range s.pending {
		s.committed[k] = v
	}
}

func (s *fakeStub) GetState(key string) ([]byte, error) {
	if s.failKeys[key] {
		return nil, fmt.Errorf("injected read failure for %s", key)
	}
	return s.committed[key], nil
}
func (s *fakeStub) PutState(key string, value []byte) error {
	s.pending[key] = value
	delete(s.deleted, key)
	return nil
}
func (s *fakeStub) DelState(key string) error {
	s.deleted[key] = true
	delete(s.pending, key)
	return nil
}
func (s *fakeStub) GetTxID() string { return s.txID }
func (s *fakeStub) GetTxTimestamp() (*timestamppb.Timestamp, error) {
	return &timestamppb.Timestamp{Seconds: s.txSeconds}, nil
}
func (s *fakeStub) SetEvent(string, []byte) error { return nil }
func (s *fakeStub) GetStateByRange(start, end string) (shim.StateQueryIteratorInterface, error) {
	var keys []string
	for k := range s.committed {
		if k >= start && k < end {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	it := &fakeIter{}
	for _, k := range keys {
		it.kvs = append(it.kvs, &queryresult.KV{Key: k, Value: s.committed[k]})
	}
	return it, nil
}

type fakeIter struct {
	kvs []*queryresult.KV
	i   int
}

func (it *fakeIter) HasNext() bool { return it.i < len(it.kvs) }
func (it *fakeIter) Next() (*queryresult.KV, error) {
	kv := it.kvs[it.i]
	it.i++
	return kv, nil
}
func (it *fakeIter) Close() error { return nil }

type fakeIdentity struct {
	msp  string
	cert *x509.Certificate
}

func newIdentity(msp, cn, ou string) *fakeIdentity {
	return &fakeIdentity{msp: msp, cert: &x509.Certificate{
		Subject: pkix.Name{CommonName: cn, OrganizationalUnit: []string{ou}},
		Issuer:  pkix.Name{CommonName: "ca." + strings.ToLower(msp)},
	}}
}
func (f *fakeIdentity) GetID() (string, error) {
	return base64.StdEncoding.EncodeToString(
		[]byte("x509::CN=" + f.cert.Subject.CommonName + "::CN=" + f.cert.Issuer.CommonName)), nil
}
func (f *fakeIdentity) GetMSPID() (string, error)                      { return f.msp, nil }
func (f *fakeIdentity) GetAttributeValue(string) (string, bool, error) { return "", false, nil }
func (f *fakeIdentity) AssertAttributeValue(string, string) error      { return fmt.Errorf("no attributes") }
func (f *fakeIdentity) GetX509Certificate() (*x509.Certificate, error) { return f.cert, nil }

var _ cid.ClientIdentity = (*fakeIdentity)(nil)

// world runs transactions against one fakeStub.
type world struct {
	t     *testing.T
	stub  *fakeStub
	clock int64
	n     int
	pc    *ProvenanceContract
	rc    *ReputationContract
	ic    *IntegrationContract
}

func newWorld(t *testing.T) *world {
	return &world{t: t, stub: newFakeStub(), clock: 1_800_000_000,
		pc: new(ProvenanceContract), rc: new(ReputationContract), ic: new(IntegrationContract)}
}

// tx runs f as one transaction submitted by id; writes commit only on success.
func (w *world) tx(id *fakeIdentity, f func(ctx contractapi.TransactionContextInterface) error) error {
	w.n++
	w.stub.begin(fmt.Sprintf("tx%06d", w.n), w.clock)
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(w.stub)
	ctx.SetClientIdentity(id)
	err := f(ctx)
	if err == nil {
		w.stub.commit()
	}
	return err
}

func (w *world) mustOK(id *fakeIdentity, what string, f func(ctx contractapi.TransactionContextInterface) error) {
	w.t.Helper()
	if err := w.tx(id, f); err != nil {
		w.t.Fatalf("%s: unexpected error: %v", what, err)
	}
}

func (w *world) mustFail(id *fakeIdentity, what, wantSubstr string, f func(ctx contractapi.TransactionContextInterface) error) {
	w.t.Helper()
	before := len(w.stub.committed)
	err := w.tx(id, f)
	if err == nil {
		w.t.Fatalf("%s: expected an error containing %q, got success", what, wantSubstr)
	}
	if !strings.Contains(err.Error(), wantSubstr) {
		w.t.Fatalf("%s: error %q does not contain %q", what, err.Error(), wantSubstr)
	}
	if len(w.stub.committed) != before {
		w.t.Fatalf("%s: a rejected transaction changed state", what)
	}
}

func (w *world) rep(actor, dim string) Reputation {
	var r Reputation
	raw := w.stub.committed[fmt.Sprintf("REPUTATION:%s:%s", actor, dim)]
	if raw == nil {
		return Reputation{Alpha: 2, Beta: 2}
	}
	_ = json.Unmarshal(raw, &r)
	return r
}

var (
	org1Admin  = newIdentity("Org1MSP", "org1admin", "admin")
	org1User   = newIdentity("Org1MSP", "user1", "client")
	org2Admin  = newIdentity("Org2MSP", "org2admin", "admin")
	org2User   = newIdentity("Org2MSP", "user1", "client") // same CN as org1User
	org2Spoof  = newIdentity("Org2MSP", "org1admin", "admin")
	arbitrator = newIdentity("Org2MSP", "arbiter", "client")
)

// setup initializes the system as org1Admin and stakes the given identities.
func setup(t *testing.T, enforce bool, stakers ...*fakeIdentity) *world {
	w := newWorld(t)
	w.mustOK(org1Admin, "InitConfig", func(c contractapi.TransactionContextInterface) error { return w.rc.InitConfig(c) })
	if !enforce {
		w.mustOK(org1Admin, "disable mapping", func(c contractapi.TransactionContextInterface) error {
			return w.rc.SetMappingEnforcement(c, "false")
		})
	}
	for _, id := range stakers {
		w.mustOK(id, "AddStake", func(c contractapi.TransactionContextInterface) error { return w.rc.AddStake(c, "10000") })
	}
	return w
}

func bridge(w *world, asset, evt, actor, value, dim string) func(contractapi.TransactionContextInterface) error {
	return func(c contractapi.TransactionContextInterface) error {
		_, err := w.ic.RecordProvenanceWithReputation(c, asset, evt, "h-"+asset, actor, value, dim, "ev")
		return err
	}
}

// ============================================================================
// Update rule, interval, weight, deterministic math
// ============================================================================

func TestTwoSidedUpdateAndReversal(t *testing.T) {
	cfg := &SystemConfig{InitialAlpha: 2, InitialBeta: 2}
	r := &Reputation{Alpha: 2, Beta: 2}
	applyRatingToAccumulator(r, 0.9, 0.7673)
	if math.Abs(r.Alpha-(2+0.9*0.7673)) > 1e-12 || math.Abs(r.Beta-(2+0.1*0.7673)) > 1e-12 {
		t.Fatalf("two-sided update wrong: %+v", r)
	}
	reverseRatingOnAccumulator(r, 0.9, 0.7673, cfg)
	if math.Abs(r.Alpha-2) > 1e-12 || math.Abs(r.Beta-2) > 1e-12 {
		t.Fatalf("reversal did not restore the prior: %+v", r)
	}
	// Binary outcomes touch exactly one parameter, as under the old rule.
	r1 := &Reputation{Alpha: 2, Beta: 2}
	applyRatingToAccumulator(r1, 1, 0.5)
	r0 := &Reputation{Alpha: 2, Beta: 2}
	applyRatingToAccumulator(r0, 0, 0.5)
	if r1.Alpha != 2.5 || r1.Beta != 2 || r0.Alpha != 2 || r0.Beta != 2.5 {
		t.Fatalf("binary outcomes: %+v %+v", r1, r0)
	}
	// No discontinuity at 0.5: the update is linear in v.
	a := &Reputation{Alpha: 2, Beta: 2}
	b := &Reputation{Alpha: 2, Beta: 2}
	applyRatingToAccumulator(a, 0.49, 1)
	applyRatingToAccumulator(b, 0.51, 1)
	if math.Abs((b.Alpha-a.Alpha)-0.02) > 1e-12 || math.Abs((a.Beta-b.Beta)-0.02) > 1e-12 {
		t.Fatalf("update not continuous at 0.5: %+v %+v", a, b)
	}
}

func TestCredibleIntervalMatchesScipy(t *testing.T) {
	// scipy.stats.beta.ppf(0.025 / 0.975, a, b), scipy 1.17.1
	cases := [][4]float64{
		{2, 2, 0.0942993240502461, 0.905700675949754},
		{2.690571, 2.07673, 0.159561908576086, 0.919645770383369},
		{5.45285, 2.38365, 0.357762278936006, 0.940876940732721},
		{10.3, 3.1, 0.519129212527411, 0.943143607338119},
		{2, 40, 0.00596311824104283, 0.128554020384146},
		{40, 2, 0.871445979615854, 0.994036881758957},
		{100.5, 20.2, 0.761376382275441, 0.89348427800859},
		{1500, 300, 0.815775516136078, 0.850189622962468},
		{2.0000001, 2.5, 0.0787055324079021, 0.855288667731518},
		{7.5, 7.5, 0.258926991549834, 0.741073008450166},
	}
	for _, c := range cases {
		ci := credibleInterval(c[0], c[1])
		if math.Abs(ci[0]-c[2]) > 1e-9 || math.Abs(ci[1]-c[3]) > 1e-9 {
			t.Errorf("Beta(%g,%g): got [%.12f, %.12f], want [%.12f, %.12f]", c[0], c[1], ci[0], ci[1], c[2], c[3])
		}
	}
}

func TestDeterministicMathAgreesWithStdlib(t *testing.T) {
	for _, x := range []float64{-30, -2.5, -1e-9, 0, 1e-12, 0.3, 1, 2.718281828, 15.5, 300} {
		if d, s := detExp(x), math.Exp(x); math.Abs(d-s) > 2e-15*math.Max(1, math.Abs(s)) {
			t.Errorf("detExp(%g)=%.17g, math.Exp=%.17g", x, d, s)
		}
	}
	for _, x := range []float64{1e-300, 1e-5, 0.5, 0.98, 1, 2, 10, 1e10} {
		if d, s := detLog(x), math.Log(x); math.Abs(d-s) > 2e-15*math.Max(1, math.Abs(s)) {
			t.Errorf("detLog(%g)=%.17g, math.Log=%.17g", x, d, s)
		}
	}
	for _, e := range []float64{0.25, 1, 34.3, 365} {
		if d, s := detPow(0.98, e), math.Pow(0.98, e); math.Abs(d-s) > 1e-14*s {
			t.Errorf("detPow(0.98,%g)=%.17g, math.Pow=%.17g", e, d, s)
		}
	}
	for _, x := range []float64{2, 2.5, 4, 10.3, 100.5, 1800} {
		lg, _ := math.Lgamma(x)
		if math.Abs(detLgamma(x)-lg) > 1e-12*math.Max(1, math.Abs(lg)) {
			t.Errorf("detLgamma(%g)=%.15g, math.Lgamma=%.15g", x, detLgamma(x), lg)
		}
	}
}

func TestRaterWeightFormula(t *testing.T) {
	w := setup(t, false)
	var got float64
	weight := func(id string) float64 {
		w.mustOK(org1Admin, "weight", func(c contractapi.TransactionContextInterface) error {
			var err error
			got, err = w.rc.calculateRaterWeight(c, id, "quality", w.clock)
			return err
		})
		return got
	}
	if v := weight("Org1MSP/fresh"); math.Abs(v-0.767261) > 1e-6 {
		t.Fatalf("fresh rater weight = %.6f, want 0.767261", v)
	}
	// Ten upheld disputes: meta Beta(12, 2).
	meta, _ := json.Marshal(Reputation{ActorID: "Org1MSP/vet", Dimension: "rating_quality", Alpha: 12, Beta: 2, TotalEvents: 10, LastTs: w.clock})
	w.stub.committed["REPUTATION:Org1MSP/vet:rating_quality"] = meta
	if v := weight("Org1MSP/vet"); math.Abs(v-1.511797) > 1e-6 {
		t.Fatalf("weight after 10 upheld disputes = %.6f, want 1.511797", v)
	}
}

// ============================================================================
// Lifecycle: stage-name bypass and sequencing
// ============================================================================

func TestStageNameEventCannotBypassStateMachine(t *testing.T) {
	w := setup(t, false, org1Admin)
	w.mustOK(org1Admin, "genesis", bridge(w, "A1", "MATERIAL_CERTIFICATION", "sup", "1", "compliance"))
	// The bypass: an unconstrained event named after a stage.
	w.mustFail(org1Admin, "AddHistoryEvent INSPECTION_PASSED", "lifecycle stage name", func(c contractapi.TransactionContextInterface) error {
		return w.pc.AddHistoryEvent(c, "A1", "INSPECTION_PASSED", "h")
	})
	w.mustFail(org1Admin, "bridge INSPECTION_PASSED", "lifecycle stage name", bridge(w, "A1", "INSPECTION_PASSED", "mfr", "1", "quality"))
	// Constrained events cannot be recorded through AddHistoryEvent either.
	w.mustFail(org1Admin, "AddHistoryEvent PRINT_JOB", "sequence-constrained", func(c contractapi.TransactionContextInterface) error {
		return w.pc.AddHistoryEvent(c, "A1", "PRINT_JOB", "h")
	})
	// CERTIFICATION still requires INSPECTION_PASSED.
	w.mustFail(org1Admin, "CERTIFICATION early", "invalid lifecycle transition", bridge(w, "A1", "CERTIFICATION", "sup", "1", "quality"))
	// Control: an ordinary unconstrained event is accepted.
	w.mustOK(org1Admin, "POST_PROCESSING", func(c contractapi.TransactionContextInterface) error {
		return w.pc.AddHistoryEvent(c, "A1", "POST_PROCESSING", "h")
	})
}

// ============================================================================
// Gates: only on authorization events; outcomes always recordable
// ============================================================================

func TestGateAppliesOnlyToAuthorizationEvents(t *testing.T) {
	w := setup(t, false, org1Admin)
	w.mustFail(org1Admin, "gate on INSPECTION", "not an authorization event type", func(c contractapi.TransactionContextInterface) error {
		return w.ic.SetReputationGate(c, "INSPECTION", "quality", "0.6", "3", "0", "true")
	})
	w.mustOK(org1Admin, "gate on PRINT_JOB_START", func(c contractapi.TransactionContextInterface) error {
		return w.ic.SetReputationGate(c, "PRINT_JOB_START", "quality", "0.6", "3", "0", "true")
	})
	w.mustFail(org1Admin, "bridge with authorization event", "carries no rating", bridge(w, "X", "PRINT_JOB_START", "mfr", "1", "quality"))

	// A manufacturer with three failed inspections: every outcome is recorded.
	for i := 0; i < 3; i++ {
		a := fmt.Sprintf("P%d", i)
		w.mustOK(org1Admin, "genesis", bridge(w, a, "MATERIAL_CERTIFICATION", "sup", "1", "compliance"))
		w.mustOK(org1Admin, "print", bridge(w, a, "PRINT_JOB", "mfrBad", "1", "quality"))
		w.mustOK(org1Admin, "failed inspection recorded", bridge(w, a, "INSPECTION", "mfrBad", "0", "quality"))
		var asset Asset
		_ = json.Unmarshal(w.stub.committed[a], &asset)
		if asset.CurrentLifecycleStage != "INSPECTION_FAILED" {
			t.Fatalf("failed inspection not recorded: stage %s", asset.CurrentLifecycleStage)
		}
	}
	// ... and the gate refuses that manufacturer the next print authorization.
	w.mustOK(org1Admin, "genesis Q", bridge(w, "Q", "MATERIAL_CERTIFICATION", "sup", "1", "compliance"))
	before := string(w.stub.committed["Q"])
	w.mustFail(org1Admin, "authorize low-reputation actor", "authorization refused", func(c contractapi.TransactionContextInterface) error {
		_, err := w.ic.AuthorizeActivity(c, "Q", "PRINT_JOB_START", "mfrBad", "h")
		return err
	})
	if string(w.stub.committed["Q"]) != before {
		t.Fatal("a refused authorization changed the asset")
	}
	// A manufacturer with three passes is authorized; the stage does not move.
	for i := 0; i < 3; i++ {
		a := fmt.Sprintf("G%d", i)
		w.mustOK(org1Admin, "genesis", bridge(w, a, "MATERIAL_CERTIFICATION", "sup", "1", "compliance"))
		w.mustOK(org1Admin, "print", bridge(w, a, "PRINT_JOB", "mfrGood", "1", "quality"))
	}
	w.mustOK(org1Admin, "authorize good actor", func(c contractapi.TransactionContextInterface) error {
		_, err := w.ic.AuthorizeActivity(c, "Q", "PRINT_JOB_START", "mfrGood", "h")
		return err
	})
	var q Asset
	_ = json.Unmarshal(w.stub.committed["Q"], &q)
	if q.CurrentLifecycleStage != "MATERIAL_CERTIFIED" || len(q.HistoryTxIDs) != 2 {
		t.Fatalf("authorization should append history without moving the stage: %+v", q)
	}
	// Authorization events cannot be recorded through AddHistoryEvent.
	w.mustFail(org1Admin, "AddHistoryEvent PRINT_JOB_START", "authorization event", func(c contractapi.TransactionContextInterface) error {
		return w.pc.AddHistoryEvent(c, "Q", "PRINT_JOB_START", "h")
	})
}

func TestGateReadFailureFailsClosed(t *testing.T) {
	w := setup(t, false, org1Admin)
	w.mustOK(org1Admin, "gate", func(c contractapi.TransactionContextInterface) error {
		return w.ic.SetReputationGate(c, "PRINT_JOB_START", "quality", "0", "0", "0", "true")
	})
	w.mustOK(org1Admin, "genesis", bridge(w, "A", "MATERIAL_CERTIFICATION", "sup", "1", "compliance"))
	w.stub.failKeys["REP_GATE:PRINT_JOB_START"] = true
	w.mustFail(org1Admin, "authorize with unreadable gate", "failed to read gate", func(c contractapi.TransactionContextInterface) error {
		_, err := w.ic.AuthorizeActivity(c, "A", "PRINT_JOB_START", "anyone", "h")
		return err
	})
}

// ============================================================================
// Identity: MSP-qualified keys
// ============================================================================

func TestSameCNInAnotherOrgIsADifferentIdentity(t *testing.T) {
	w := setup(t, false, org1User)
	// Org2's "user1" does not share Org1's "user1" stake.
	w.mustFail(org2User, "Org2 user1 rating without own stake", "insufficient stake",
		bridge(w, "S1", "MATERIAL_CERTIFICATION", "sup", "1", "compliance"))
	w.mustOK(org1User, "Org1 user1 rating with its stake", bridge(w, "S2", "MATERIAL_CERTIFICATION", "sup", "1", "compliance"))
	// An Org2 certificate carrying the admin's CN is not an admin.
	w.mustFail(org2Spoof, "spoofed admin sets gate", "unauthorized", func(c contractapi.TransactionContextInterface) error {
		return w.ic.SetReputationGate(c, "PRINT_JOB_START", "quality", "0.9", "0", "0", "true")
	})
	w.mustFail(org2Spoof, "spoofed admin adds arbitrator", "unauthorized", func(c contractapi.TransactionContextInterface) error {
		return w.rc.AddArbitrator(c, "Org2MSP/org1admin")
	})
	// Self-rating guard at the identity level still holds.
	w.mustFail(org1User, "rate own CN", "self-rating", bridge(w, "S3", "MATERIAL_CERTIFICATION", "user1", "1", "compliance"))
	w.mustFail(org1User, "rate own key", "self-rating", bridge(w, "S4", "MATERIAL_CERTIFICATION", "Org1MSP/user1", "1", "compliance"))
}

// ============================================================================
// Mapping policy: registry, organization-level guard, rules
// ============================================================================

func mappingWorld(t *testing.T) *world {
	w := setup(t, true, org1User, org2User, org1Admin, org2Admin)
	reg := func(id *fakeIdentity, label, role string) {
		w.mustOK(id, "register "+label, func(c contractapi.TransactionContextInterface) error {
			return w.rc.RegisterActor(c, label, role)
		})
	}
	reg(org1Admin, "mfrA", "manufacturer")
	reg(org2Admin, "supA", "supplier")
	reg(org2Admin, "labB", "inspector")
	reg(org2Admin, "logA", "logistics")
	reg(org1Admin, "custX", "customer")
	rule := func(evt, rated, dims, subs string) {
		w.mustOK(org1Admin, "rule "+evt, func(c contractapi.TransactionContextInterface) error {
			return w.rc.SetMappingRule(c, evt, rated, dims, subs)
		})
	}
	rule("MATERIAL_CERTIFICATION", "supplier", "compliance", "manufacturer,inspector")
	rule("PRINT_JOB", "manufacturer", "quality", "inspector")
	rule("INSPECTION", "manufacturer", "quality", "inspector,regulator")
	rule("CERTIFICATION", "supplier", "compliance,quality", "regulator")
	rule("DELIVERY", "logistics", "delivery", "customer")
	return w
}

func TestMappingPolicyEnforcement(t *testing.T) {
	w := mappingWorld(t)

	// Material certification of an Org2 supplier, submitted by Org1 (manufacturer).
	w.mustOK(org1User, "counterparty material cert", bridge(w, "M1", "MATERIAL_CERTIFICATION", "supA", "1", "compliance"))
	// The supplier's own organization cannot certify it.
	w.mustFail(org2User, "self-org material cert", "same organization",
		bridge(w, "M2", "MATERIAL_CERTIFICATION", "supA", "1", "compliance"))
	// Print completion of the Org1 manufacturer: only Org2 holds the inspector role.
	w.mustFail(org1User, "manufacturer rates itself", "same organization",
		bridge(w, "M1", "PRINT_JOB", "mfrA", "1", "quality"))
	w.mustOK(org2User, "inspector rates manufacturer", bridge(w, "M1", "PRINT_JOB", "mfrA", "1", "quality"))
	// Wrong dimension, wrong role, unregistered label, missing rule.
	w.mustOK(org1User, "genesis M3", bridge(w, "M3", "MATERIAL_CERTIFICATION", "supA", "1", "compliance"))
	w.mustFail(org2User, "wrong dimension", "does not rate dimension",
		bridge(w, "M3", "PRINT_JOB", "mfrA", "1", "delivery"))
	w.mustFail(org1User, "wrong role", "registered as",
		bridge(w, "M4", "MATERIAL_CERTIFICATION", "logA", "1", "compliance"))
	w.mustFail(org1User, "unregistered label", "not registered",
		bridge(w, "M5", "MATERIAL_CERTIFICATION", "ghost", "1", "compliance"))
	w.mustFail(org2User, "no rule", "no mapping rule",
		bridge(w, "M3", "POST_PROCESSING", "mfrA", "1", "quality"))
	// Submitter role: CERTIFICATION needs a regulator; Org1 has none yet.
	w.mustOK(org2User, "inspection pass", bridge(w, "M1", "INSPECTION", "mfrA", "1", "quality"))
	w.mustFail(org1User, "certification without regulator role", "holds none of the roles",
		bridge(w, "M1", "CERTIFICATION", "supA", "1", "compliance"))
	w.mustOK(org1Admin, "register regulator", func(c contractapi.TransactionContextInterface) error {
		return w.rc.RegisterActor(c, "regX", "regulator")
	})
	w.mustOK(org1User, "certification by regulator org", bridge(w, "M1", "CERTIFICATION", "supA", "1", "compliance"))

	// Registry ownership: Org2 cannot re-bind Org1's label; a client cannot register.
	w.mustFail(org2Admin, "re-bind label", "cannot be re-bound", func(c contractapi.TransactionContextInterface) error {
		return w.rc.RegisterActor(c, "mfrA", "supplier")
	})
	w.mustFail(org1User, "client registers", "only an administrator", func(c contractapi.TransactionContextInterface) error {
		return w.rc.RegisterActor(c, "mfrB", "manufacturer")
	})
	w.mustFail(org1Admin, "label shaped like an identity key", "contain no '/'", func(c contractapi.TransactionContextInterface) error {
		return w.rc.RegisterActor(c, "Org2MSP/user1", "manufacturer")
	})
	// The direct rating path applies the same organization-level guard.
	w.mustFail(org1User, "direct self-org rating", "same organization", func(c contractapi.TransactionContextInterface) error {
		_, err := w.rc.SubmitRating(c, "mfrA", "quality", "1", "ev", "0")
		return err
	})
	w.mustOK(org2User, "direct counterparty rating", func(c contractapi.TransactionContextInterface) error {
		_, err := w.rc.SubmitRating(c, "mfrA", "quality", "1", "ev", "0")
		return err
	})
}

// ============================================================================
// Rating IDs, disputes
// ============================================================================

func TestRatingIDsUniqueWithinOneSecond(t *testing.T) {
	w := setup(t, false, org1Admin)
	// Same rater, actor and dimension, same transaction second.
	w.mustOK(org1Admin, "a", bridge(w, "R1", "MATERIAL_CERTIFICATION", "sup", "1", "compliance"))
	w.mustOK(org1Admin, "b", bridge(w, "R2", "MATERIAL_CERTIFICATION", "sup", "1", "compliance"))
	n := 0
	for k := range w.stub.committed {
		if strings.HasPrefix(k, "RATING:") {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("expected 2 distinct rating records, found %d", n)
	}
	if r := w.rep("sup", "compliance"); r.TotalEvents != 2 {
		t.Fatalf("accumulator events = %d, want 2", r.TotalEvents)
	}
}

func TestDisputeByRatedOrganizationReversesBothHalves(t *testing.T) {
	w := mappingWorld(t)
	w.mustOK(org1Admin, "add arbitrator", func(c contractapi.TransactionContextInterface) error {
		return w.rc.AddArbitrator(c, "Org2MSP/arbiter")
	})
	w.mustOK(org1User, "genesis", bridge(w, "D1", "MATERIAL_CERTIFICATION", "supA", "1", "compliance"))
	var ratingID string
	w.mustOK(org2User, "print", bridge(w, "D1", "PRINT_JOB", "mfrA", "1", "quality"))
	if err := w.tx(org2User, func(c contractapi.TransactionContextInterface) error {
		var err error
		ratingID, err = w.ic.RecordProvenanceWithReputation(c, "D1", "INSPECTION", "h", "mfrA", "0.3", "quality", "ev")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	before := w.rep("mfrA", "quality")
	// A third party cannot dispute; the rated organization can.
	w.mustFail(org2Admin, "third-party dispute", "only the rated actor", func(c contractapi.TransactionContextInterface) error {
		_, err := w.rc.InitiateDispute(c, ratingID, "x")
		return err
	})
	var disputeID string
	if err := w.tx(org1Admin, func(c contractapi.TransactionContextInterface) error {
		var err error
		disputeID, err = w.rc.InitiateDispute(c, ratingID, "inspection misattributed")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	w.mustOK(arbitrator, "overturn", func(c contractapi.TransactionContextInterface) error {
		return w.rc.ResolveDispute(c, disputeID, "overturned", "evidence")
	})
	after := w.rep("mfrA", "quality")
	var rating Rating
	_ = json.Unmarshal(w.stub.committed[ratingID], &rating)
	if math.Abs((before.Alpha-after.Alpha)-rating.Weight*0.3) > 1e-12 ||
		math.Abs((before.Beta-after.Beta)-rating.Weight*0.7) > 1e-12 ||
		after.TotalEvents != before.TotalEvents-1 {
		t.Fatalf("reversal: before %+v after %+v weight %g", before, after, rating.Weight)
	}
	var stake Stake
	_ = json.Unmarshal(w.stub.committed["STAKE:Org2MSP/user1"], &stake)
	if math.Abs(stake.Balance-9000) > 1e-9 {
		t.Fatalf("rater stake after slash = %g, want 9000", stake.Balance)
	}
	if meta := w.rep("Org2MSP/user1", "rating_quality"); meta.Beta != 3 {
		t.Fatalf("rater meta-reputation beta = %g, want 3", meta.Beta)
	}
}

func TestResetStakeIsAdminOnly(t *testing.T) {
	w := setup(t, false, org1User)
	w.mustFail(org2User, "reset another's stake", "unauthorized", func(c contractapi.TransactionContextInterface) error {
		return w.rc.ResetStake(c, "Org1MSP/user1")
	})
}
