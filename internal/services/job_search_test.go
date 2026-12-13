package services

import (
	"testing"
	"time"
)

func TestNextScheduledRun(t *testing.T) {
	loc := time.FixedZone("UTC+7", 7*3600)
	now := time.Date(2026, 12, 13, 14, 0, 0, 0, loc)

	next, err := NextScheduledRun(now, []string{"08:30", "19:00"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := time.Date(2026, 12, 13, 19, 0, 0, 0, loc)
	if !next.Equal(expected) {
		t.Fatalf("got %v, want %v", next, expected)
	}

	nextTomorrow, err := NextScheduledRun(now, []string{"08:30"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expectedTomorrow := time.Date(2026, 12, 14, 8, 30, 0, 0, loc)
	if !nextTomorrow.Equal(expectedTomorrow) {
		t.Fatalf("got %v, want %v", nextTomorrow, expectedTomorrow)
	}
}

func TestNextScheduledRunInvalid(t *testing.T) {
	if _, err := NextScheduledRun(time.Now(), []string{"25:99"}); err == nil {
		t.Fatal("expected error for invalid schedule")
	}
}

func TestBuildJobEmbed(t *testing.T) {
	embed := BuildJobEmbed(JobItem{
		Title:        "Backend Intern",
		URL:          "https://topdev.vn/jobs/123",
		Source:       "search:serper",
		PublishedAt:  "2026-12-13",
		Role:         "Backend Intern",
		Company:      "Acme Tech",
		Level:        "Intern",
		Location:     "Hà Nội",
		TechStack:    []string{"Go", "PostgreSQL"},
		Requirements: "Biết Go cơ bản",
		Benefits:     "Hỗ trợ 4M",
		Score:        9,
		UsedAI:       true,
	})

	if embed.Color != 0x2ECC71 {
		t.Fatalf("got color %x, want 0x2ECC71", embed.Color)
	}
	if embed.URL != "https://topdev.vn/jobs/123" {
		t.Fatalf("unexpected URL: %s", embed.URL)
	}
	if len(embed.Fields) != 5 {
		t.Fatalf("got %d fields, want 5", len(embed.Fields))
	}
}
