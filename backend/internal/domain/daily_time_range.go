package domain

// DailyTimeRange is a daily, minute-precision window in the server timezone.
// Start is inclusive and End is exclusive; Start > End crosses midnight.
type DailyTimeRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}
