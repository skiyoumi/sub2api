package dto

import (
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestUsageSpeedMetadataVisibility(t *testing.T) {
	v := 8.0
	log := &service.UsageLog{UpstreamSpeedMetadata: &service.UpstreamSpeedMetadata{
		Source: "chiyi_headers", Basis: "dispatch_declaration", Status: "valid", Speed: "ultrafast",
		Billing: "paid", Multiplier: &v, Applied: true, CustomerMultiplier: &v,
	}}
	user := UsageLogFromService(log)
	require.Equal(t, "ultrafast", user.UpstreamSpeedMetadata.Speed)
	require.Nil(t, user.UpstreamSpeedMetadata.Multiplier)
	require.Empty(t, user.UpstreamSpeedMetadata.Billing)
	require.Equal(t, 8.0, *user.UpstreamSpeedMetadata.CustomerMultiplier)
	admin := UsageLogFromServiceAdmin(log)
	require.Equal(t, "paid", admin.UpstreamSpeedMetadata.Billing)
	require.Equal(t, 8.0, *admin.UpstreamSpeedMetadata.Multiplier)
}
