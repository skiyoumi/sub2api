package service

import (
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

type DailyTimeRange = domain.DailyTimeRange

// ValidateFreeOpenAIFastTimeRanges also validates saved windows while disabled,
// so switching the feature back on cannot activate malformed configuration.
func ValidateFreeOpenAIFastTimeRanges(ranges []DailyTimeRange) error {
	for i, window := range ranges {
		start, startErr := time.Parse("15:04", window.Start)
		end, endErr := time.Parse("15:04", window.End)
		if startErr != nil || endErr != nil || start.Format("15:04") != window.Start || end.Format("15:04") != window.End {
			return fmt.Errorf("free Fast time range %d must use HH:mm for both start and end", i+1)
		}
		if window.Start == window.End {
			return fmt.Errorf("free Fast time range %d must have different start and end times; leave ranges empty for all day", i+1)
		}
	}
	return nil
}

// FreeOpenAIFastAt evaluates the policy at the request's pricing time, without
// caching whether a window is currently active. Empty ranges mean all day.
func (g *Group) FreeOpenAIFastAt(at time.Time) bool {
	if g == nil || !g.FreeOpenAIFast || !groupSupportsOpenAIFast(g.Platform) {
		return false
	}
	return freeOpenAITierAt(g.FreeOpenAIFastTimeRanges, at)
}

func (g *Group) FreeOpenAIUltrafastAt(at time.Time) bool {
	if g == nil || !g.FreeOpenAIUltrafast || !groupSupportsOpenAIFast(g.Platform) {
		return false
	}
	return freeOpenAITierAt(g.FreeOpenAIUltrafastTimeRanges, at)
}

func freeOpenAITierAt(ranges []DailyTimeRange, at time.Time) bool {
	if len(ranges) == 0 {
		return true
	}
	// Fail closed for invalid persisted data rather than granting all-day relief.
	if ValidateFreeOpenAIFastTimeRanges(ranges) != nil {
		return false
	}
	clock := at.In(timezone.Location()).Format("15:04")
	for _, window := range ranges {
		if window.Start < window.End {
			if clock >= window.Start && clock < window.End {
				return true
			}
		} else if clock >= window.Start || clock < window.End {
			return true
		}
	}
	return false
}

func cloneFreeOpenAIFastTimeRanges(ranges []DailyTimeRange) []DailyTimeRange {
	return append([]DailyTimeRange{}, ranges...)
}
