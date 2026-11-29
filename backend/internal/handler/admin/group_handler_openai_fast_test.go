package admin

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupRequestsDecodeForceOpenAIFast(t *testing.T) {
	var createReq CreateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"name":"fast","force_openai_fast":true,"free_openai_fast":true}`), &createReq))
	require.True(t, createReq.ForceOpenAIFast)
	require.True(t, createReq.FreeOpenAIFast)

	var updateReq UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"force_openai_fast":false,"free_openai_fast":false}`), &updateReq))
	require.NotNil(t, updateReq.ForceOpenAIFast)
	require.False(t, *updateReq.ForceOpenAIFast)
	require.NotNil(t, updateReq.FreeOpenAIFast)
	require.False(t, *updateReq.FreeOpenAIFast)

	var omitted UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{}`), &omitted))
	require.Nil(t, omitted.ForceOpenAIFast)
	require.Nil(t, omitted.FreeOpenAIFast)
}

func TestGroupRequestsDecodeForceOpenAIUltrafast(t *testing.T) {
	var createReq CreateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"name":"ultrafast","force_openai_ultrafast":true}`), &createReq))
	require.True(t, createReq.ForceOpenAIUltrafast)
	require.False(t, createReq.ForceOpenAIFast)

	var updateReq UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"force_openai_fast":false,"force_openai_ultrafast":true}`), &updateReq))
	require.NotNil(t, updateReq.ForceOpenAIUltrafast)
	require.True(t, *updateReq.ForceOpenAIUltrafast)
	require.NotNil(t, updateReq.ForceOpenAIFast)
	require.False(t, *updateReq.ForceOpenAIFast)

	var omitted UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{}`), &omitted))
	require.Nil(t, omitted.ForceOpenAIUltrafast)
}

func TestGroupRequestsDecodeFreeFastTimeRanges(t *testing.T) {
	var create CreateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"free_openai_fast":true,"free_openai_fast_time_ranges":[{"start":"22:00","end":"02:00"}]}`), &create))
	require.Len(t, create.FreeOpenAIFastTimeRanges, 1)
	require.Equal(t, "22:00", create.FreeOpenAIFastTimeRanges[0].Start)

	var omitted, cleared, changed UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{}`), &omitted))
	require.Nil(t, omitted.FreeOpenAIFastTimeRanges)
	require.NoError(t, json.Unmarshal([]byte(`{"free_openai_fast_time_ranges":[]}`), &cleared))
	require.NotNil(t, cleared.FreeOpenAIFastTimeRanges)
	require.Empty(t, *cleared.FreeOpenAIFastTimeRanges)
	require.NoError(t, json.Unmarshal([]byte(`{"free_openai_fast_time_ranges":[{"start":"09:00","end":"11:00"}]}`), &changed))
	require.NotNil(t, changed.FreeOpenAIFastTimeRanges)
	require.Len(t, *changed.FreeOpenAIFastTimeRanges, 1)
}
