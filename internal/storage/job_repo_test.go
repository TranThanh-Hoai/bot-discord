package storage

import (
	"context"
	"testing"
)

func TestJobStoreQueryFilterBoundariesAndPagination(t *testing.T) {
	store, err := NewJobStore(":memory:", nil)
	if err != nil {
		t.Fatalf("NewJobStore: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	seed := []JobRecord{
		{
			URLHash:      "aaaa1111222233334444",
			Title:        "Backend Intern (Go)",
			URL:          "https://topdev.vn/jobs/go-1",
			Source:       "search:serper",
			Role:         "Backend Intern (Go)",
			Company:      "Acme Go",
			Level:        "Intern",
			Location:     "Hà Nội",
			TechStack:    []string{"Go", "PostgreSQL"},
			Requirements: "Biết Golang và SQL cơ bản",
			Score:        9,
			CreatedAt:    "2026-12-31T10:00:00Z",
		},
		{
			URLHash:      "bbbb1111222233334444",
			Title:        "Python Django Intern",
			URL:          "https://topdev.vn/jobs/py-2",
			Source:       "search:serper",
			Role:         "Python Backend Intern",
			Company:      "PyCorp",
			Level:        "Intern",
			Location:     "TP.HCM",
			TechStack:    []string{"Python", "Django", "MongoDB"},
			Requirements: "Deploy lên Google Cloud",
			Score:        8,
			CreatedAt:    "2026-12-31T09:00:00Z",
		},
		{
			URLHash:      "cccc1111222233334444",
			Title:        "Fresher Frontend React/JavaScript",
			URL:          "https://topdev.vn/jobs/fe-3",
			Source:       "search:serper",
			Role:         "Frontend Fresher",
			Company:      "WebStudio",
			Level:        "Fresher",
			Location:     "Remote",
			WorkMode:     "Remote",
			TechStack:    []string{"JavaScript", "React"},
			Requirements: "Biết ReactJS",
			Score:        7,
			CreatedAt:    "2026-12-31T08:00:00Z",
		},
		{
			URLHash:      "dddd1111222233334444",
			Title:        "Fresher Java Spring Boot",
			URL:          "https://topdev.vn/jobs/java-4",
			Source:       "search:serper",
			Role:         "Java Backend Fresher",
			Company:      "BankTech",
			Level:        "Fresher",
			Location:     "Hà Nội",
			TechStack:    []string{"Java", "Spring Boot"},
			Requirements: "Java Core, OOP",
			Score:        8,
			CreatedAt:    "2026-12-31T07:00:00Z",
		},
	}

	for _, rec := range seed {
		if err := store.SaveJob(ctx, rec); err != nil {
			t.Fatalf("SaveJob(%s): %v", rec.URLHash, err)
		}
	}

	// 1. "go" filter must match Go/Golang job ONLY, NOT "Django", "MongoDB", or "Google Cloud"
	goJobs, totalGo, err := store.QueryJobs(ctx, JobFilter{Stack: "go"})
	if err != nil {
		t.Fatalf("QueryJobs(go): %v", err)
	}
	if totalGo != 1 || len(goJobs) != 1 || goJobs[0].Company != "Acme Go" {
		t.Fatalf("expected only Acme Go for stack=go, got total=%d jobs=%+v", totalGo, goJobs)
	}

	// 2. "java" filter must match Java/Spring job ONLY, NOT "JavaScript"
	javaJobs, totalJava, err := store.QueryJobs(ctx, JobFilter{Stack: "java"})
	if err != nil {
		t.Fatalf("QueryJobs(java): %v", err)
	}
	if totalJava != 1 || javaJobs[0].Company != "BankTech" {
		t.Fatalf("expected only BankTech for stack=java, got total=%d jobs=%+v", totalJava, javaJobs)
	}

	// 3. Location + MinScore filter
	hnTop, totalHN, err := store.QueryJobs(ctx, JobFilter{Location: "hn", MinScore: 8})
	if err != nil || totalHN != 2 || len(hnTop) != 2 {
		t.Fatalf("expected 2 Hanoi score>=8 jobs, got total=%d err=%v", totalHN, err)
	}

	// 4. ShortID lookup & Tay Ninh / Long An filter
	got, err := store.GetJobByShortID(ctx, "aaaa11112222")
	if err != nil || got.Company != "Acme Go" {
		t.Fatalf("GetJobByShortID failed: got=%+v err=%v", got, err)
	}

	if err := store.SaveJob(ctx, JobRecord{
		URLHash:   "eeee1111222233334444",
		Title:     "IT Software Intern",
		URL:       "https://jobsgo.vn/viec-lam/la-1",
		Source:    "rss",
		Role:      "Software Intern",
		Company:   "LongAnTech",
		Level:     "Intern",
		Location:  "Đức Hòa, Long An",
		TechStack: []string{"C#", "SQL"},
		Score:     8,
		CreatedAt: "2026-12-31T11:00:00Z",
	}); err != nil {
		t.Fatalf("SaveJob(LongAn): %v", err)
	}
	tnJobs, totalTN, err := store.QueryJobs(ctx, JobFilter{Location: "tayninh"})
	if err != nil || totalTN != 1 || tnJobs[0].Company != "LongAnTech" {
		t.Fatalf("expected LongAnTech for location=tayninh, got total=%d err=%v", totalTN, err)
	}
}

func TestJobStoreBookmarksReportsAndSubscriptions(t *testing.T) {
	store, err := NewJobStore(":memory:", nil)
	if err != nil {
		t.Fatalf("NewJobStore: %v", err)
	}
	defer store.Close()
	ctx := context.Background()

	rec := JobRecord{
		URLHash:   "1234567890abcdef1234",
		Title:     "Golang Intern",
		URL:       "https://topdev.vn/jobs/go-intern",
		Source:    "github:awesome-jobs/vietnam",
		Role:      "Golang Intern",
		Company:   "CloudVN",
		Level:     "Intern",
		Location:  "TP.HCM",
		TechStack: []string{"Go", "Docker"},
		Score:     9,
	}
	if err := store.SaveJob(ctx, rec); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}

	// Bookmark + Note preservation across state change
	if err := store.SetBookmarkNote(ctx, "user-1", rec.URLHash, "Nộp CV bản Backend"); err != nil {
		t.Fatalf("SetBookmarkNote: %v", err)
	}
	if err := store.SetBookmarkState(ctx, "user-1", rec.URLHash, BookmarkStateApplied); err != nil {
		t.Fatalf("SetBookmarkState: %v", err)
	}

	bm, err := store.GetBookmark(ctx, "user-1", rec.URLHash)
	if err != nil || bm == nil {
		t.Fatalf("GetBookmark: bm=%v err=%v", bm, err)
	}
	if bm.State != BookmarkStateApplied || bm.Note != "Nộp CV bản Backend" {
		t.Fatalf("expected applied state with preserved note, got %+v", bm)
	}

	list, total, err := store.ListBookmarks(ctx, "user-1", BookmarkStateApplied, 5, 0)
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("ListBookmarks failed: total=%d err=%v", total, err)
	}

	// Subscriptions & CV profile preservation
	if err := store.UpdateCVSummary(ctx, "user-1", "SV năm 4 biết Go, Docker, SQL"); err != nil {
		t.Fatalf("UpdateCVSummary: %v", err)
	}
	if err := store.UpsertSubscription(ctx, JobSubscription{
		UserID:    "user-1",
		Stacks:    "go, python",
		Levels:    "intern",
		Locations: "hcm",
		MinScore:  8,
		NotifyDM:  true,
		Active:    true,
	}); err != nil {
		t.Fatalf("UpsertSubscription: %v", err)
	}

	sub, err := store.GetSubscription(ctx, "user-1")
	if err != nil || sub == nil || sub.CVSummary != "SV năm 4 biết Go, Docker, SQL" || !sub.Active {
		t.Fatalf("expected CVSummary preserved after UpsertSubscription, got %+v err=%v", sub, err)
	}

	matchedSubs, err := store.MatchSubscribersForJob(ctx, rec)
	if err != nil || len(matchedSubs) != 1 || matchedSubs[0].UserID != "user-1" {
		t.Fatalf("expected user-1 to match Go Intern HCM job, got %+v err=%v", matchedSubs, err)
	}

	// Reporting: 1st user report hides only for user-1; 2nd user report hides globally
	cnt1, hidden1, err := store.ReportJob(ctx, "user-1", rec.URLHash, false)
	if err != nil || cnt1 != 1 || hidden1 {
		t.Fatalf("1st report unexpected: cnt=%d hidden=%v err=%v", cnt1, hidden1, err)
	}
	_, totalForReporter, _ := store.QueryJobs(ctx, JobFilter{ViewerUserID: "user-1"})
	_, totalForOthers, _ := store.QueryJobs(ctx, JobFilter{ViewerUserID: "user-2"})
	if totalForReporter != 0 || totalForOthers != 1 {
		t.Fatalf("expected hidden for reporter (got %d) and visible for others (got %d)", totalForReporter, totalForOthers)
	}

	cnt2, hidden2, err := store.ReportJob(ctx, "user-2", rec.URLHash, false)
	if err != nil || cnt2 != 2 || !hidden2 {
		t.Fatalf("2nd report should hide globally: cnt=%d hidden=%v err=%v", cnt2, hidden2, err)
	}
	_, totalGlobal, _ := store.QueryJobs(ctx, JobFilter{})
	if totalGlobal != 0 {
		t.Fatalf("expected 0 visible jobs after 2 reports, got %d", totalGlobal)
	}
}
