package config

import (
	"testing"
	"time"
)

func TestParseTokenLimits_ValidEntries(t *testing.T) {
	raw := "abc123:100:300,vip-token:200:60"

	result := parseTokenLimits(raw)

	if len(result) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(result))
	}

	abc, ok := result["abc123"]
	if !ok {
		t.Fatal("expected token abc123 to be present")
	}
	if abc.Limit != 100 || abc.BlockTime != 300*time.Second {
		t.Fatalf("unexpected config for abc123: %+v", abc)
	}

	vip, ok := result["vip-token"]
	if !ok {
		t.Fatal("expected token vip-token to be present")
	}
	if vip.Limit != 200 || vip.BlockTime != 60*time.Second {
		t.Fatalf("unexpected config for vip-token: %+v", vip)
	}
}

func TestParseTokenLimits_EmptyString(t *testing.T) {
	result := parseTokenLimits("")
	if len(result) != 0 {
		t.Fatalf("expected empty map, got %d entries", len(result))
	}
}

func TestParseTokenLimits_IgnoresInvalidEntries(t *testing.T) {
	raw := "valid-token:10:60,malformed-entry,another:notanumber:60"

	result := parseTokenLimits(raw)

	if len(result) != 1 {
		t.Fatalf("expected only 1 valid entry, got %d: %+v", len(result), result)
	}
	if _, ok := result["valid-token"]; !ok {
		t.Fatal("expected valid-token to be parsed correctly")
	}
}
