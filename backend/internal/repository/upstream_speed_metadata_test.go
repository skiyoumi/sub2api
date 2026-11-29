package repository

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func usageLogArgIndex(t *testing.T, name string) int {
	t.Helper()
	for i, column := range strings.Split(usageLogSelectColumns, ",") {
		if strings.TrimSpace(column) == name {
			return i - 1
		} // SELECT includes id first.
	}
	t.Fatalf("unknown usage column %q", name)
	return -1
}

func TestUpstreamSpeedMetadataInsertWiring(t *testing.T) {
	multiplier := 1.5
	metadata := &service.UpstreamSpeedMetadata{Source: "chiyi_headers", Basis: "dispatch_declaration", Status: "valid", Speed: "fast", Billing: "paid", Multiplier: &multiplier, Applied: true}
	prepared := prepareUsageLogInsert(&service.UsageLog{UpstreamSpeedMetadata: metadata})
	i := usageLogArgIndex(t, "upstream_speed_metadata")
	require.Equal(t, "jsonb", usageLogInsertArgTypes[i])
	var stored service.UpstreamSpeedMetadata
	require.NoError(t, json.Unmarshal([]byte(prepared.args[i].(string)), &stored))
	require.Equal(t, metadata, &stored)
	absent := prepareUsageLogInsert(&service.UsageLog{})
	require.Nil(t, absent.args[i])
}
