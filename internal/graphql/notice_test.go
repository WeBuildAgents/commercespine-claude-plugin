package graphql

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCapacityProjection(t *testing.T) {
	var r gqlResponse
	err := json.Unmarshal([]byte(`{
	  "data":{"capacityWarnings":"user alias"},
	  "extensions":{
	    "capacityFiltered":[{"accountId":"example","code":"ACCOUNT_CAPACITY_BLOCKED","upgradeUrl":"UNTRUSTED"}],
	    "capacityWarnings":[{"accountId":"allowed","graceUntil":"2026-01-12T00:00:00.000Z","exceeded":[
	      {"dimension":"CAMPAIGNS","used":520,"limit":500,"coverage":"PARTIAL","private":"UNTRUSTED"}
	    ]}],
	    "private":"UNTRUSTED"
	  }
	}`), &r)
	if err != nil {
		t.Fatal(err)
	}
	data, err := r.result()
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"user alias", "capacityFiltered", "graceUntil", "PARTIAL", "CAMPAIGNS", "520", "500", billingURL} {
		if !strings.Contains(string(data), value) {
			t.Errorf("missing %s", value)
		}
	}
	if strings.Contains(string(data), "UNTRUSTED") {
		t.Fatal("unsafe response")
	}
}

func TestCapacityReasonAndOrdinaryResult(t *testing.T) {
	var r gqlResponse
	if err := json.Unmarshal([]byte(`{"error":{"code":"ACCOUNT_CAPACITY_BLOCKED","details":{"upgradeUrl":"UNTRUSTED","accountId":"example","private":"UNTRUSTED"}}}`), &r); err != nil {
		t.Fatal(err)
	}
	failure := r.capacityError()
	if failure == nil || failure.CapacityCode != "ACCOUNT_CAPACITY_BLOCKED" || !strings.Contains(failure.Error(), billingURL) || strings.Contains(failure.Error(), "UNTRUSTED") {
		t.Fatal("unsafe business refusal")
	}
	if !isAuthError([]gqlError{{Extensions: capacityReason{Code: "UNAUTHENTICATED"}}}) {
		t.Fatal("authentication failure lost")
	}
	ordinary := gqlResponse{Data: json.RawMessage(`{"amazonAccounts":[]}`)}
	result, err := ordinary.result()
	if err != nil || string(result) != string(ordinary.Data) {
		t.Fatal("ordinary shape changed")
	}
}
