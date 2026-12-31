package services

import (
	"context"
	"strings"
	"testing"
	"time"

	"bot-discord/internal/storage"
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

func TestBuildJobEmbedAndComponents(t *testing.T) {
	embed := BuildJobEmbed(JobItem{
		ShortID:      "abcdef123456",
		Title:        "Backend Intern",
		URL:          "https://topdev.vn/jobs/123",
		Source:       "search:serper",
		PublishedAt:  "2026-12-13",
		Role:         "Backend Intern",
		Company:      "Acme Tech",
		Level:        "Intern",
		Location:     "Hà Nội",
		WorkMode:     "Hybrid",
		Salary:       "4 - 6 triệu",
		Deadline:     "2027-01-15",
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
	if !strings.Contains(embed.Description, "4 - 6 triệu") || !strings.Contains(embed.Description, "2027-01-15") {
		t.Fatalf("expected salary & deadline in description banner, got %q", embed.Description)
	}

	comps := BuildJobCardComponents("abcdef123456", "https://topdev.vn/jobs/123")
	if len(comps) != 1 {
		t.Fatalf("expected 1 action row on job card, got %d", len(comps))
	}
}

func TestDirectStoreReadsDoNotBlockWhileScanIsRunning(t *testing.T) {
	store, err := storage.NewJobStore(":memory:", nil)
	if err != nil {
		t.Fatalf("NewJobStore: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.SaveJob(ctx, storage.JobRecord{
		URLHash:   "ff00112233445566",
		Title:     "Python Intern",
		URL:       "https://topdev.vn/jobs/py",
		Source:    "rss",
		Role:      "Python Intern",
		Company:   "FastTech",
		Level:     "Intern",
		Location:  "TP.HCM",
		TechStack: []string{"Python"},
		Score:     8,
	}); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}

	svc := NewJobSearchService("python", "scripts/job_search/search.py", 30, nil)
	svc.AttachStore(store)

	// Simulate an active long-running /scan holding scanMu
	svc.scanMu.Lock()
	defer svc.scanMu.Unlock()

	items, err := svc.Recent(ctx, 5)
	if err != nil || len(items) != 1 || items[0].Company != "FastTech" {
		t.Fatalf("Recent() failed or blocked under scanMu: items=%+v err=%v", items, err)
	}

	stats, err := svc.Stats(ctx)
	if err != nil || stats["notified"] != 1 || stats["total"] != 1 {
		t.Fatalf("Stats() failed under scanMu: stats=%+v err=%v", stats, err)
	}
}
