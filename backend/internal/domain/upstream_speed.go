package domain

// UpstreamSpeedMetadata is a provider declaration, not a reconciled invoice or
// proof of the speed ultimately served after a provider-internal retry.
type UpstreamSpeedMetadata struct {
	Source             string   `json:"source"`
	Basis              string   `json:"basis"`
	Status             string   `json:"status"`
	Speed              string   `json:"speed,omitempty"`
	Billing            string   `json:"billing,omitempty"`
	Multiplier         *float64 `json:"multiplier,omitempty"`
	Issue              string   `json:"issue,omitempty"`
	BodyTierConflict   bool     `json:"body_tier_conflict,omitempty"`
	Applied            bool     `json:"applied"`
	CustomerMultiplier *float64 `json:"customer_multiplier,omitempty"`
}
