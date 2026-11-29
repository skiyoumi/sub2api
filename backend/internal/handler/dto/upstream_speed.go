package dto

import "github.com/Wei-Shaw/sub2api/internal/service"

func userFacingUpstreamSpeedMetadata(metadata *service.UpstreamSpeedMetadata) *service.UpstreamSpeedMetadata {
	if metadata == nil {
		return nil
	}
	// Users see the declaration and their own pricing outcome. Supplier-side
	// billing and multipliers are reserved for the admin usage details.
	return &service.UpstreamSpeedMetadata{
		Source: metadata.Source, Basis: metadata.Basis, Status: metadata.Status,
		Speed: metadata.Speed, Applied: metadata.Applied,
		CustomerMultiplier: metadata.CustomerMultiplier,
	}
}
