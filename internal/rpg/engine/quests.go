package engine

import (
	"fmt"
	"time"
)

// DailyPeriodKey returns the UTC date key (YYYY-MM-DD) for daily quests.
func DailyPeriodKey(now time.Time) string {
	return now.UTC().Format("2006-01-02")
}

// WeeklyPeriodKey returns the ISO week key (YYYY-Www) for weekly quests.
func WeeklyPeriodKey(now time.Time) string {
	year, week := now.UTC().ISOWeek()
	return fmt.Sprintf("%04d-W%02d", year, week)
}
