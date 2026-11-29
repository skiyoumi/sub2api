package repository

import (
	"encoding/json"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

func nullUpstreamSpeedMetadataJSON(metadata *domain.UpstreamSpeedMetadata) any {
	if metadata == nil {
		return nil
	}
	data, err := json.Marshal(metadata)
	if err != nil {
		logger.LegacyPrintf("repository.usage", "invalid upstream speed metadata skipped: %v", err)
		return nil
	}
	return string(data)
}
