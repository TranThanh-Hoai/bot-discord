package commands

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"bot-discord/internal/config"
	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/cooldown"
	"bot-discord/internal/services"
	"bot-discord/internal/storage"
)

func TestJobBrowseCustomIDLengthAndRoundTrip(t *testing.T) {
	orig := jobBrowseState{
		Stack:    "frontend",
		Level:    "fresher",
		Location: "remote",
		MinScore: 8,
		Page:     12,
		Keyword:  "công ty phần mềm quốc tế rất dài tại thành phố hồ chí minh: backend",
	}
	cid := encodeBrowseCustomID("stack", orig)
	if utf8.RuneCountInString(cid) > interactions.MaxCustomIDLength {
		t.Fatalf("custom_id exceeded 100 chars: len=%d id=%q", utf8.RuneCountInString(cid), cid)
	}

	act, decoded := decodeBrowseCustomID(cid)
	if act != "stack" || decoded.Stack != "frontend" || decoded.Level != "fresher" || decoded.Location != "remote" || decoded.MinScore != 8 || decoded.Page != 12 {
		t.Fatalf("unexpected decoded state: act=%s state=%+v", act, decoded)
	}
}

func TestJobHandlerViewsAndHelpTopics(t *testing.T) {
	store, err := storage.NewJobStore(":memory:", nil)
	if err != nil {
		t.Fatalf("NewJobStore: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	rec := storage.JobRecord{
		URLHash:   "9988776655443322",
		Title:     "Golang Backend Intern",
		URL:       "https://topdev.vn/jobs/go-intern",
		Source:    "github:awesome-jobs/vietnam",
		Role:      "Golang Backend Intern",
		Company:   "GopherVN",
		Level:     "Intern",
		Location:  "Hà Nội",
		Salary:    "5 triệu",
		WorkMode:  "Hybrid",
		TechStack: []string{"Go", "PostgreSQL"},
		Score:     9,
	}
	if err := store.SaveJob(ctx, rec); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	if err := store.SetBookmarkNote(ctx, "u1", rec.URLHash, "PV vòng 1 thứ 6"); err != nil {
		t.Fatalf("SetBookmarkNote: %v", err)
	}

	svc := services.NewJobSearchService("python", "scripts/job_search/search.py", 30, nil)
	svc.AttachStore(store)
	jh := NewJobHandler(svc, store, cooldown.NewManager(), &config.Config{JobScanCooldownSeconds: 180}, nil)

	// 1. Browse View
	browseEmbed, browseComps, err := jh.buildBrowseView(ctx, defaultBrowseState(), "u1")
	if err != nil {
		t.Fatalf("buildBrowseView: %v", err)
	}
	if !strings.Contains(browseEmbed.Description, "GopherVN") || len(browseComps) != 4 {
		t.Fatalf("unexpected browse view: desc=%q rows=%d", browseEmbed.Description, len(browseComps))
	}

	// 2. Saved View
	savedEmbed, savedComps, err := jh.buildSavedView(ctx, "u1", "all", 0)
	if err != nil {
		t.Fatalf("buildSavedView: %v", err)
	}
	if !strings.Contains(savedEmbed.Description, "PV vòng 1 thứ 6") || len(savedComps) != 2 {
		t.Fatalf("unexpected saved view: desc=%q rows=%d", savedEmbed.Description, len(savedComps))
	}

	// 3. Help View (both RPG and Jobs tabs)
	helpJobsEmbed, helpComps := buildHelpView("jobs")
	if !strings.Contains(helpJobsEmbed.Title, "Tìm Việc") || len(helpComps) != 1 {
		t.Fatalf("unexpected jobs help view: %s", helpJobsEmbed.Title)
	}
	helpRPGEmbed, _ := buildHelpView("rpg")
	if !strings.Contains(helpRPGEmbed.Title, "RPG") {
		t.Fatalf("unexpected rpg help view: %s", helpRPGEmbed.Title)
	}
}
