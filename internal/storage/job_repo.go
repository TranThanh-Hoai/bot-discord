package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	BookmarkStateSaved   = "saved"
	BookmarkStateApplied = "applied"
)

// ErrJobNotFound is returned when a job short ID or URL hash does not exist.
var ErrJobNotFound = errors.New("job not found")

// JobRecord represents a persisted job posting in data/jobs.db.
type JobRecord struct {
	URLHash      string   `json:"url_hash"`
	ShortID      string   `json:"short_id"`
	Title        string   `json:"title"`
	URL          string   `json:"url"`
	Source       string   `json:"source"`
	PublishedAt  string   `json:"published_at"`
	Status       string   `json:"status"`
	Role         string   `json:"role"`
	Company      string   `json:"company"`
	Level        string   `json:"level"`
	Location     string   `json:"location"`
	TechStack    []string `json:"tech_stack"`
	Requirements string   `json:"requirements"`
	Benefits     string   `json:"benefits"`
	Salary       string   `json:"salary"`
	WorkMode     string   `json:"work_mode"`
	Deadline     string   `json:"deadline"`
	Reason       string   `json:"reason"`
	Score        int      `json:"score"`
	UsedAI       bool     `json:"used_ai"`
	ReportCount  int      `json:"report_count"`
	CreatedAt    string   `json:"created_at"`
}

// JobFilter specifies interactive search & filter criteria for /job list.
type JobFilter struct {
	Stack          string // all | go | python | java | node | dotnet | php | frontend | mobile | data | devops | qa
	Level          string // all | intern | fresher | junior
	Location       string // all | hn | hcm | dn | remote
	MinScore       int
	Keyword        string
	ViewerUserID   string // hides jobs reported by this viewer
	Limit          int
	Offset         int
}

// BookmarkedJob pairs a JobRecord with a user's personal tracking state and note.
type BookmarkedJob struct {
	Job       JobRecord
	State     string
	Note      string
	UpdatedAt string
}

// JobSubscription stores a user's personalized job alert criteria and optional CV summary.
type JobSubscription struct {
	UserID    string
	Stacks    string
	Levels    string
	Locations string
	MinScore  int
	NotifyDM  bool
	CVSummary string
	Active    bool
	UpdatedAt string
}

// JobStatsSummary aggregates job counts, bookmark counts, and active subscriber counts.
type JobStatsSummary struct {
	ByStatus          map[string]int
	Total             int
	TotalBookmarks    int
	ActiveSubscribers int
}

// JobStore manages direct pure-Go SQLite access to data/jobs.db (WAL mode).
type JobStore struct {
	db     *sql.DB
	dbPath string
	log    *slog.Logger
}

// NewJobStore opens (or creates) the job SQLite database, migrates tables/columns,
// and optionally imports legacy records from scripts/job_search/jobs.db.
func NewJobStore(dbPath string, log *slog.Logger) (*JobStore, error) {
	if log == nil {
		log = slog.Default()
	}
	if strings.TrimSpace(dbPath) == "" {
		return nil, errors.New("job dbPath must not be empty")
	}

	if dbPath != ":memory:" {
		dir := filepath.Dir(dbPath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create job db dir %q: %w", dir, err)
			}
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open job sqlite %q: %w", dbPath, err)
	}
	if dbPath == ":memory:" {
		db.SetMaxOpenConns(1)
	} else {
		db.SetMaxOpenConns(2)
	}

	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	}
	if dbPath != ":memory:" {
		pragmas = append(pragmas, "PRAGMA journal_mode = WAL;")
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply job db pragma %q: %w", p, err)
		}
	}

	js := &JobStore{
		db:     db,
		dbPath: dbPath,
		log:    log,
	}
	if err := js.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate job db: %w", err)
	}

	if dbPath != ":memory:" {
		js.tryImportLegacy("scripts/job_search/jobs.db")
	}

	log.Info("job sqlite storage initialized", "path", dbPath)
	return js, nil
}

// DBPath returns the configured SQLite database path.
func (s *JobStore) DBPath() string {
	if s == nil {
		return ""
	}
	return s.dbPath
}

// Close closes the underlying SQLite connection.
func (s *JobStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *JobStore) migrate() error {
	const baseSchema = `
CREATE TABLE IF NOT EXISTS jobs (
	url_hash TEXT PRIMARY KEY,
	canonical_url TEXT NOT NULL,
	title TEXT NOT NULL,
	source TEXT NOT NULL,
	published_at TEXT DEFAULT '',
	status TEXT NOT NULL,
	score INTEGER DEFAULT 0,
	summary_json TEXT DEFAULT '{}',
	created_at TEXT NOT NULL,
	fingerprint TEXT DEFAULT '',
	level TEXT DEFAULT '',
	company TEXT DEFAULT '',
	location TEXT DEFAULT '',
	tech_stack TEXT DEFAULT '',
	salary TEXT DEFAULT '',
	work_mode TEXT DEFAULT '',
	deadline TEXT DEFAULT '',
	report_count INTEGER DEFAULT 0
);

CREATE TABLE IF NOT EXISTS job_bookmarks (
	user_id TEXT NOT NULL,
	url_hash TEXT NOT NULL,
	state TEXT NOT NULL DEFAULT 'saved',
	note TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY (user_id, url_hash)
);

CREATE INDEX IF NOT EXISTS idx_job_bookmarks_user ON job_bookmarks(user_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS job_reports (
	user_id TEXT NOT NULL,
	url_hash TEXT NOT NULL,
	created_at TEXT NOT NULL,
	PRIMARY KEY (user_id, url_hash)
);

CREATE TABLE IF NOT EXISTS job_subscriptions (
	user_id TEXT PRIMARY KEY,
	stacks TEXT NOT NULL DEFAULT '',
	levels TEXT NOT NULL DEFAULT '',
	locations TEXT NOT NULL DEFAULT '',
	min_score INTEGER NOT NULL DEFAULT 7,
	notify_dm INTEGER NOT NULL DEFAULT 0,
	cv_summary TEXT NOT NULL DEFAULT '',
	active INTEGER NOT NULL DEFAULT 1,
	updated_at TEXT NOT NULL
);
`
	if _, err := s.db.Exec(baseSchema); err != nil {
		return err
	}

	// Ensure columns exist if upgrading an older jobs.db file
	existing := make(map[string]bool)
	rows, err := s.db.Query(`PRAGMA table_info(jobs)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid, notNull, pk int
		var name, colType string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err == nil {
			existing[name] = true
		}
	}
	_ = rows.Close()

	extraCols := [][2]string{
		{"fingerprint", "TEXT DEFAULT ''"},
		{"level", "TEXT DEFAULT ''"},
		{"company", "TEXT DEFAULT ''"},
		{"location", "TEXT DEFAULT ''"},
		{"tech_stack", "TEXT DEFAULT ''"},
		{"salary", "TEXT DEFAULT ''"},
		{"work_mode", "TEXT DEFAULT ''"},
		{"deadline", "TEXT DEFAULT ''"},
		{"report_count", "INTEGER DEFAULT 0"},
	}
	for _, col := range extraCols {
		if !existing[col[0]] {
			if _, err := s.db.Exec(fmt.Sprintf("ALTER TABLE jobs ADD COLUMN %s %s", col[0], col[1])); err != nil {
				return err
			}
		}
	}

	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status);`,
		`CREATE INDEX IF NOT EXISTS idx_jobs_status_created ON jobs(status, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_jobs_fingerprint ON jobs(fingerprint, status);`,
	}
	for _, idxSQL := range indexes {
		if _, err := s.db.Exec(idxSQL); err != nil {
			return err
		}
	}
	return nil
}

func (s *JobStore) tryImportLegacy(legacyRelPath string) {
	absTarget, err1 := filepath.Abs(s.dbPath)
	absLegacy, err2 := filepath.Abs(legacyRelPath)
	if err1 != nil || err2 != nil || strings.EqualFold(absTarget, absLegacy) {
		return
	}
	info, err := os.Stat(absLegacy)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return
	}

	legacyDB, err := sql.Open("sqlite", absLegacy)
	if err != nil {
		return
	}
	defer legacyDB.Close()

	rows, err := legacyDB.Query(`
		SELECT url_hash, canonical_url, title, source, published_at, status, score, summary_json, created_at
		FROM jobs
	`)
	if err != nil {
		return
	}
	defer rows.Close()

	imported := 0
	for rows.Next() {
		var h, u, t, src, pub, st, sumJSON, created string
		var score int
		if err := rows.Scan(&h, &u, &t, &src, &pub, &st, &score, &sumJSON, &created); err != nil {
			continue
		}
		res, err := s.db.Exec(`
			INSERT OR IGNORE INTO jobs (
				url_hash, canonical_url, title, source, published_at, status, score, summary_json, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, h, u, t, src, pub, st, score, sumJSON, created)
		if err == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				imported++
			}
		}
	}
	if imported > 0 {
		s.log.Info("imported legacy jobs from scripts/job_search/jobs.db", "imported", imported)
	}
}

type summaryJSONPayload struct {
	Role         string   `json:"role"`
	Company      string   `json:"company"`
	Level        string   `json:"level"`
	Location     string   `json:"location"`
	TechStack    []string `json:"tech_stack"`
	Requirements string   `json:"requirements"`
	Benefits     string   `json:"benefits"`
	Salary       string   `json:"salary"`
	WorkMode     string   `json:"work_mode"`
	Deadline     string   `json:"deadline"`
	Reason       string   `json:"reason"`
	Score        int      `json:"score"`
	UsedAI       bool     `json:"used_ai"`
}

func hydrateJobRecord(
	urlHash, canonicalURL, title, source, publishedAt, status string,
	score int,
	sumRaw, createdAt, colLevel, colCompany, colLocation, colTech, colSalary, colWorkMode, colDeadline string,
	reportCount int,
) JobRecord {
	var parsed summaryJSONPayload
	if strings.TrimSpace(sumRaw) != "" {
		_ = json.Unmarshal([]byte(sumRaw), &parsed)
	}

	shortID := urlHash
	if len(shortID) > 12 {
		shortID = shortID[:12]
	}

	role := strings.TrimSpace(parsed.Role)
	if role == "" {
		role = title
	}
	company := strings.TrimSpace(colCompany)
	if company == "" {
		company = strings.TrimSpace(parsed.Company)
	}
	if company == "" {
		company = "Xem trong link"
	}
	level := strings.TrimSpace(colLevel)
	if level == "" {
		level = strings.TrimSpace(parsed.Level)
	}
	if level == "" {
		level = "IT"
	}
	location := strings.TrimSpace(colLocation)
	if location == "" {
		location = strings.TrimSpace(parsed.Location)
	}
	if location == "" {
		location = "Chưa rõ"
	}

	stack := parsed.TechStack
	if len(stack) == 0 && strings.TrimSpace(colTech) != "" {
		for _, part := range strings.Split(colTech, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				stack = append(stack, trimmed)
			}
		}
	}

	salary := strings.TrimSpace(colSalary)
	if salary == "" {
		salary = strings.TrimSpace(parsed.Salary)
	}
	workMode := strings.TrimSpace(colWorkMode)
	if workMode == "" {
		workMode = strings.TrimSpace(parsed.WorkMode)
	}
	deadline := strings.TrimSpace(colDeadline)
	if deadline == "" {
		deadline = strings.TrimSpace(parsed.Deadline)
	}
	if score == 0 && parsed.Score > 0 {
		score = parsed.Score
	}

	return JobRecord{
		URLHash:      urlHash,
		ShortID:      shortID,
		Title:        title,
		URL:          canonicalURL,
		Source:       source,
		PublishedAt:  publishedAt,
		Status:       status,
		Role:         role,
		Company:      company,
		Level:        level,
		Location:     location,
		TechStack:    stack,
		Requirements: strings.TrimSpace(parsed.Requirements),
		Benefits:     strings.TrimSpace(parsed.Benefits),
		Salary:       salary,
		WorkMode:     workMode,
		Deadline:     deadline,
		Reason:       strings.TrimSpace(parsed.Reason),
		Score:        score,
		UsedAI:       parsed.UsedAI,
		ReportCount:  reportCount,
		CreatedAt:    createdAt,
	}
}

// SaveJob inserts or updates a JobRecord directly (useful for Go tests and administrative updates).
func (s *JobStore) SaveJob(ctx context.Context, rec JobRecord) error {
	if rec.URLHash == "" {
		return errors.New("url_hash is required")
	}
	if rec.Status == "" {
		rec.Status = "notified"
	}
	if rec.CreatedAt == "" {
		rec.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	sumBytes, err := json.Marshal(summaryJSONPayload{
		Role:         rec.Role,
		Company:      rec.Company,
		Level:        rec.Level,
		Location:     rec.Location,
		TechStack:    rec.TechStack,
		Requirements: rec.Requirements,
		Benefits:     rec.Benefits,
		Salary:       rec.Salary,
		WorkMode:     rec.WorkMode,
		Deadline:     rec.Deadline,
		Reason:       rec.Reason,
		Score:        rec.Score,
		UsedAI:       rec.UsedAI,
	})
	if err != nil {
		return err
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT OR REPLACE INTO jobs (
			url_hash, canonical_url, title, source, published_at,
			status, score, summary_json, created_at,
			level, company, location, tech_stack, salary, work_mode, deadline, report_count
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		rec.URLHash, rec.URL, rec.Title, rec.Source, rec.PublishedAt,
		rec.Status, rec.Score, string(sumBytes), rec.CreatedAt,
		rec.Level, rec.Company, rec.Location, strings.Join(rec.TechStack, ","),
		rec.Salary, rec.WorkMode, rec.Deadline, rec.ReportCount,
	)
	return err
}

// GetJobByShortID looks up a job by its full URL hash or 8..64 char prefix.
func (s *JobStore) GetJobByShortID(ctx context.Context, shortID string) (*JobRecord, error) {
	prefix := strings.ToLower(strings.TrimSpace(shortID))
	if len(prefix) < 6 {
		return nil, ErrJobNotFound
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT url_hash, canonical_url, title, source, COALESCE(published_at, ''), status, COALESCE(score, 0),
		       COALESCE(summary_json, '{}'), created_at,
		       COALESCE(level, ''), COALESCE(company, ''), COALESCE(location, ''), COALESCE(tech_stack, ''),
		       COALESCE(salary, ''), COALESCE(work_mode, ''), COALESCE(deadline, ''), COALESCE(report_count, 0)
		FROM jobs
		WHERE url_hash LIKE ?
		LIMIT 1
	`, prefix+"%")

	var h, u, t, src, pub, st, sumRaw, created, lvl, comp, loc, tech, sal, wm, dl string
	var score, repCnt int
	if err := row.Scan(&h, &u, &t, &src, &pub, &st, &score, &sumRaw, &created, &lvl, &comp, &loc, &tech, &sal, &wm, &dl, &repCnt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrJobNotFound
		}
		return nil, err
	}
	rec := hydrateJobRecord(h, u, t, src, pub, st, score, sumRaw, created, lvl, comp, loc, tech, sal, wm, dl, repCnt)
	return &rec, nil
}

// QueryJobs returns paginated notified jobs matching interactive filter criteria plus total matched count.
func (s *JobStore) QueryJobs(ctx context.Context, f JobFilter) ([]JobRecord, int, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 5
	}
	if limit > 25 {
		limit = 25
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	reportedByViewer := make(map[string]bool)
	if strings.TrimSpace(f.ViewerUserID) != "" {
		rRows, err := s.db.QueryContext(ctx, `SELECT url_hash FROM job_reports WHERE user_id = ?`, f.ViewerUserID)
		if err == nil {
			for rRows.Next() {
				var h string
				if rRows.Scan(&h) == nil {
					reportedByViewer[h] = true
				}
			}
			_ = rRows.Close()
		}
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT url_hash, canonical_url, title, source, COALESCE(published_at, ''), status, COALESCE(score, 0),
		       COALESCE(summary_json, '{}'), created_at,
		       COALESCE(level, ''), COALESCE(company, ''), COALESCE(location, ''), COALESCE(tech_stack, ''),
		       COALESCE(salary, ''), COALESCE(work_mode, ''), COALESCE(deadline, ''), COALESCE(report_count, 0)
		FROM jobs
		WHERE status = 'notified' AND COALESCE(report_count, 0) < 2
		ORDER BY created_at DESC
		LIMIT 600
	`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var matched []JobRecord
	for rows.Next() {
		var h, u, t, src, pub, st, sumRaw, created, lvl, comp, loc, tech, sal, wm, dl string
		var score, repCnt int
		if err := rows.Scan(&h, &u, &t, &src, &pub, &st, &score, &sumRaw, &created, &lvl, &comp, &loc, &tech, &sal, &wm, &dl, &repCnt); err != nil {
			continue
		}
		if reportedByViewer[h] {
			continue
		}
		rec := hydrateJobRecord(h, u, t, src, pub, st, score, sumRaw, created, lvl, comp, loc, tech, sal, wm, dl, repCnt)
		if matchesJobFilter(rec, f) {
			matched = append(matched, rec)
		}
	}

	total := len(matched)
	if offset >= total {
		return []JobRecord{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return matched[offset:end], total, nil
}

// GetStats computes status totals, bookmark counts, and active subscriber counts directly from SQLite.
func (s *JobStore) GetStats(ctx context.Context) (*JobStatsSummary, error) {
	out := &JobStatsSummary{
		ByStatus: make(map[string]int),
	}
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM jobs GROUP BY status`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var st string
		var cnt int
		if err := rows.Scan(&st, &cnt); err == nil {
			out.ByStatus[st] = cnt
			out.Total += cnt
		}
	}
	_ = rows.Close()

	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM job_bookmarks`).Scan(&out.TotalBookmarks)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM job_subscriptions WHERE active = 1`).Scan(&out.ActiveSubscribers)
	return out, nil
}

// SetBookmarkState saves or updates a user's job bookmark state ('saved' or 'applied') while preserving notes.
func (s *JobStore) SetBookmarkState(ctx context.Context, userID, urlHash, state string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if state == "" {
		state = BookmarkStateSaved
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO job_bookmarks (user_id, url_hash, state, note, created_at, updated_at)
		VALUES (?, ?, ?, '', ?, ?)
		ON CONFLICT(user_id, url_hash) DO UPDATE SET
			state = excluded.state,
			updated_at = excluded.updated_at
	`, userID, urlHash, state, now, now)
	return err
}

// SetBookmarkNote saves or updates a personal note on a bookmarked job (creating a 'saved' bookmark if needed).
func (s *JobStore) SetBookmarkNote(ctx context.Context, userID, urlHash, note string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO job_bookmarks (user_id, url_hash, state, note, created_at, updated_at)
		VALUES (?, ?, 'saved', ?, ?, ?)
		ON CONFLICT(user_id, url_hash) DO UPDATE SET
			note = excluded.note,
			updated_at = excluded.updated_at
	`, userID, urlHash, strings.TrimSpace(note), now, now)
	return err
}

// GetBookmark fetches a single user bookmark record if present.
func (s *JobStore) GetBookmark(ctx context.Context, userID, urlHash string) (*BookmarkedJob, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT b.state, b.note, b.updated_at,
		       j.url_hash, j.canonical_url, j.title, j.source, COALESCE(j.published_at, ''), j.status, COALESCE(j.score, 0),
		       COALESCE(j.summary_json, '{}'), j.created_at,
		       COALESCE(j.level, ''), COALESCE(j.company, ''), COALESCE(j.location, ''), COALESCE(j.tech_stack, ''),
		       COALESCE(j.salary, ''), COALESCE(j.work_mode, ''), COALESCE(j.deadline, ''), COALESCE(j.report_count, 0)
		FROM job_bookmarks b
		JOIN jobs j ON j.url_hash = b.url_hash
		WHERE b.user_id = ? AND b.url_hash = ?
	`, userID, urlHash)

	var bState, bNote, bUpd string
	var h, u, t, src, pub, st, sumRaw, created, lvl, comp, loc, tech, sal, wm, dl string
	var score, repCnt int
	if err := row.Scan(&bState, &bNote, &bUpd, &h, &u, &t, &src, &pub, &st, &score, &sumRaw, &created, &lvl, &comp, &loc, &tech, &sal, &wm, &dl, &repCnt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &BookmarkedJob{
		Job:       hydrateJobRecord(h, u, t, src, pub, st, score, sumRaw, created, lvl, comp, loc, tech, sal, wm, dl, repCnt),
		State:     bState,
		Note:      bNote,
		UpdatedAt: bUpd,
	}, nil
}

// DeleteBookmark removes a job from a user's saved list.
func (s *JobStore) DeleteBookmark(ctx context.Context, userID, urlHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM job_bookmarks WHERE user_id = ? AND url_hash = ?`, userID, urlHash)
	return err
}

// ListBookmarks returns paginated bookmarked/applied jobs for userID.
func (s *JobStore) ListBookmarks(ctx context.Context, userID, stateFilter string, limit, offset int) ([]BookmarkedJob, int, error) {
	if limit <= 0 {
		limit = 5
	}
	if offset < 0 {
		offset = 0
	}

	whereState := ""
	argsCount := []any{userID}
	if stateFilter != "" && stateFilter != "all" {
		whereState = " AND b.state = ?"
		argsCount = append(argsCount, stateFilter)
	}

	var total int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM job_bookmarks b
		JOIN jobs j ON j.url_hash = b.url_hash
		WHERE b.user_id = ?`+whereState, argsCount...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 || offset >= total {
		return []BookmarkedJob{}, total, nil
	}

	argsQuery := append(append([]any{}, argsCount...), limit, offset)
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.state, b.note, b.updated_at,
		       j.url_hash, j.canonical_url, j.title, j.source, COALESCE(j.published_at, ''), j.status, COALESCE(j.score, 0),
		       COALESCE(j.summary_json, '{}'), j.created_at,
		       COALESCE(j.level, ''), COALESCE(j.company, ''), COALESCE(j.location, ''), COALESCE(j.tech_stack, ''),
		       COALESCE(j.salary, ''), COALESCE(j.work_mode, ''), COALESCE(j.deadline, ''), COALESCE(j.report_count, 0)
		FROM job_bookmarks b
		JOIN jobs j ON j.url_hash = b.url_hash
		WHERE b.user_id = ?`+whereState+`
		ORDER BY b.updated_at DESC
		LIMIT ? OFFSET ?
	`, argsQuery...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []BookmarkedJob
	for rows.Next() {
		var bState, bNote, bUpd string
		var h, u, t, src, pub, st, sumRaw, created, lvl, comp, loc, tech, sal, wm, dl string
		var score, repCnt int
		if err := rows.Scan(&bState, &bNote, &bUpd, &h, &u, &t, &src, &pub, &st, &score, &sumRaw, &created, &lvl, &comp, &loc, &tech, &sal, &wm, &dl, &repCnt); err != nil {
			continue
		}
		list = append(list, BookmarkedJob{
			Job:       hydrateJobRecord(h, u, t, src, pub, st, score, sumRaw, created, lvl, comp, loc, tech, sal, wm, dl, repCnt),
			State:     bState,
			Note:      bNote,
			UpdatedAt: bUpd,
		})
	}
	return list, total, nil
}

// ReportJob records a user report for an expired/spam job and hides it globally once 2 users (or a moderator) report it.
func (s *JobStore) ReportJob(ctx context.Context, userID, urlHash string, forceHide bool) (int, bool, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO job_reports (user_id, url_hash, created_at)
		VALUES (?, ?, ?)
	`, userID, urlHash, now); err != nil {
		return 0, false, err
	}

	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM job_reports WHERE url_hash = ?`, urlHash).Scan(&count); err != nil {
		return 0, false, err
	}

	hidden := forceHide || count >= 2
	effectiveCount := count
	if forceHide && effectiveCount < 2 {
		effectiveCount = 2
	}
	if hidden {
		_, err := s.db.ExecContext(ctx, `
			UPDATE jobs SET report_count = ?, status = 'reported_expired' WHERE url_hash = ?
		`, effectiveCount, urlHash)
		return effectiveCount, true, err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET report_count = ? WHERE url_hash = ?`, effectiveCount, urlHash)
	return effectiveCount, false, err
}

// UpsertSubscription saves personalized job alert preferences while preserving existing CVSummary if empty.
func (s *JobStore) UpsertSubscription(ctx context.Context, sub JobSubscription) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if sub.MinScore <= 0 {
		sub.MinScore = 7
	}
	if sub.MinScore > 10 {
		sub.MinScore = 10
	}
	notifyDM := 0
	if sub.NotifyDM {
		notifyDM = 1
	}
	active := 0
	if sub.Active {
		active = 1
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO job_subscriptions (
			user_id, stacks, levels, locations, min_score, notify_dm, cv_summary, active, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			stacks = excluded.stacks,
			levels = excluded.levels,
			locations = excluded.locations,
			min_score = excluded.min_score,
			notify_dm = excluded.notify_dm,
			cv_summary = CASE WHEN excluded.cv_summary != '' THEN excluded.cv_summary ELSE job_subscriptions.cv_summary END,
			active = excluded.active,
			updated_at = excluded.updated_at
	`,
		sub.UserID,
		normalizeCSVLower(sub.Stacks),
		normalizeCSVLower(sub.Levels),
		normalizeCSVLower(sub.Locations),
		sub.MinScore,
		notifyDM,
		strings.TrimSpace(sub.CVSummary),
		active,
		now,
	)
	return err
}

// UpdateCVSummary stores or updates a user's CV/skills profile without overwriting existing alert toggles.
func (s *JobStore) UpdateCVSummary(ctx context.Context, userID, cvSummary string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO job_subscriptions (
			user_id, stacks, levels, locations, min_score, notify_dm, cv_summary, active, updated_at
		) VALUES (?, '', '', '', 7, 0, ?, 0, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			cv_summary = excluded.cv_summary,
			updated_at = excluded.updated_at
	`, userID, strings.TrimSpace(cvSummary), now)
	return err
}

// SetSubscriptionActive toggles active alert delivery for userID.
func (s *JobStore) SetSubscriptionActive(ctx context.Context, userID string, active bool) error {
	val := 0
	if active {
		val = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx, `
		UPDATE job_subscriptions SET active = ?, updated_at = ? WHERE user_id = ?
	`, val, now, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 && active {
		return s.UpsertSubscription(ctx, JobSubscription{
			UserID:   userID,
			MinScore: 7,
			Active:   true,
		})
	}
	return nil
}

// GetSubscription retrieves a user's subscription & CV profile if stored.
func (s *JobStore) GetSubscription(ctx context.Context, userID string) (*JobSubscription, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT user_id, stacks, levels, locations, min_score, notify_dm, cv_summary, active, updated_at
		FROM job_subscriptions
		WHERE user_id = ?
	`, userID)

	var sub JobSubscription
	var dmInt, activeInt int
	if err := row.Scan(
		&sub.UserID, &sub.Stacks, &sub.Levels, &sub.Locations,
		&sub.MinScore, &dmInt, &sub.CVSummary, &activeInt, &sub.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	sub.NotifyDM = dmInt != 0
	sub.Active = activeInt != 0
	return &sub, nil
}

// MatchSubscribersForJob returns all active subscribers whose preferences match rec.
func (s *JobStore) MatchSubscribersForJob(ctx context.Context, rec JobRecord) ([]JobSubscription, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT user_id, stacks, levels, locations, min_score, notify_dm, cv_summary, active, updated_at
		FROM job_subscriptions
		WHERE active = 1 AND min_score <= ?
	`, rec.Score)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var matched []JobSubscription
	for rows.Next() {
		var sub JobSubscription
		var dmInt, activeInt int
		if err := rows.Scan(
			&sub.UserID, &sub.Stacks, &sub.Levels, &sub.Locations,
			&sub.MinScore, &dmInt, &sub.CVSummary, &activeInt, &sub.UpdatedAt,
		); err != nil {
			continue
		}
		sub.NotifyDM = dmInt != 0
		sub.Active = activeInt != 0
		if subscriptionMatchesJob(sub, rec) {
			matched = append(matched, sub)
		}
	}
	return matched, nil
}

func normalizeCSVLower(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	parts := strings.Split(raw, ",")
	var out []string
	seen := make(map[string]bool)
	for _, p := range parts {
		clean := strings.ToLower(strings.TrimSpace(p))
		if clean != "" && clean != "all" && !seen[clean] {
			seen[clean] = true
			out = append(out, clean)
		}
	}
	return strings.Join(out, ",")
}

func subscriptionMatchesJob(sub JobSubscription, rec JobRecord) bool {
	if rec.Score < sub.MinScore {
		return false
	}
	if sub.Stacks != "" {
		ok := false
		for _, st := range strings.Split(sub.Stacks, ",") {
			if matchesStackCategory(rec, st) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if sub.Levels != "" {
		ok := false
		for _, lv := range strings.Split(sub.Levels, ",") {
			if matchesLevelCategory(rec, lv) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if sub.Locations != "" {
		ok := false
		for _, loc := range strings.Split(sub.Locations, ",") {
			if matchesLocationCategory(rec, loc) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func matchesJobFilter(rec JobRecord, f JobFilter) bool {
	if f.MinScore > 0 && rec.Score < f.MinScore {
		return false
	}
	if f.Stack != "" && f.Stack != "all" && !matchesStackCategory(rec, f.Stack) {
		return false
	}
	if f.Level != "" && f.Level != "all" && !matchesLevelCategory(rec, f.Level) {
		return false
	}
	if f.Location != "" && f.Location != "all" && !matchesLocationCategory(rec, f.Location) {
		return false
	}
	if kw := strings.ToLower(strings.TrimSpace(f.Keyword)); kw != "" {
		haystack := strings.ToLower(strings.Join([]string{
			rec.Title, rec.Role, rec.Company, rec.Location, rec.WorkMode,
			strings.Join(rec.TechStack, " "), rec.Requirements, rec.Benefits, rec.Salary,
		}, " "))
		for _, tok := range strings.Fields(kw) {
			if !containsTokenAware(haystack, tok) {
				return false
			}
		}
	}
	return true
}

var stackAliasMap = map[string][]string{
	"go":       {"go", "golang"},
	"golang":   {"go", "golang"},
	"python":   {"python", "fastapi", "django", "flask"},
	"java":     {"java", "spring", "springboot", "spring boot"},
	"node":     {"node", "nodejs", "node.js", "nestjs", "express", "typescript"},
	"dotnet":   {".net", "dotnet", "c#", "aspnet", "asp.net"},
	"php":      {"php", "laravel", "symfony"},
	"frontend": {"frontend", "front-end", "react", "reactjs", "nextjs", "next.js", "vue", "vuejs", "angular"},
	"mobile":   {"mobile", "flutter", "react native", "android", "kotlin", "ios", "swift"},
	"data":     {"data", "ai", "ml", "machine learning", "pytorch", "tensorflow", "etl", "analytics"},
	"devops":   {"devops", "cloud", "aws", "kubernetes", "k8s", "docker", "ci/cd", "sre"},
	"qa":       {"qa", "qc", "tester", "automation test", "manual test", "selenium"},
}

func matchesStackCategory(rec JobRecord, category string) bool {
	key := strings.ToLower(strings.TrimSpace(category))
	if key == "" || key == "all" {
		return true
	}
	aliases, ok := stackAliasMap[key]
	if !ok {
		aliases = []string{key}
	}

	for _, item := range rec.TechStack {
		lowItem := strings.ToLower(strings.TrimSpace(item))
		for _, al := range aliases {
			if lowItem == al || containsTokenAware(lowItem, al) {
				return true
			}
		}
	}

	haystack := strings.ToLower(rec.Title + " " + rec.Role + " " + rec.Requirements)
	for _, al := range aliases {
		if containsTokenAware(haystack, al) {
			return true
		}
	}
	return false
}

func matchesLevelCategory(rec JobRecord, category string) bool {
	key := strings.ToLower(strings.TrimSpace(category))
	if key == "" || key == "all" {
		return true
	}
	lvl := strings.ToLower(rec.Level + " " + rec.Role + " " + rec.Title)
	switch key {
	case "intern":
		return strings.Contains(lvl, "intern") || strings.Contains(lvl, "thực tập") || strings.Contains(lvl, "thuc tap") || containsTokenAware(lvl, "tts")
	case "fresher":
		return strings.Contains(lvl, "fresher") || strings.Contains(lvl, "mới ra trường") || strings.Contains(lvl, "entry")
	case "junior":
		return strings.Contains(lvl, "junior")
	default:
		return strings.Contains(lvl, key)
	}
}

func matchesLocationCategory(rec JobRecord, category string) bool {
	key := strings.ToLower(strings.TrimSpace(category))
	if key == "" || key == "all" {
		return true
	}
	loc := strings.ToLower(rec.Location + " " + rec.WorkMode + " " + rec.Title)
	switch key {
	case "hcm", "tp.hcm", "hồ chí minh", "ho chi minh":
		return strings.Contains(loc, "hcm") || strings.Contains(loc, "hồ chí minh") || strings.Contains(loc, "ho chi minh") || strings.Contains(loc, "sài gòn") || strings.Contains(loc, "sai gon") || strings.Contains(loc, "thủ đức") || strings.Contains(loc, "thu duc")
	case "tayninh", "tay_ninh", "longan", "long_an", "tây ninh", "tay ninh", "long an":
		return strings.Contains(loc, "tây ninh") || strings.Contains(loc, "tay ninh") || strings.Contains(loc, "long an") || strings.Contains(loc, "đức hòa") || strings.Contains(loc, "duc hoa") || strings.Contains(loc, "bến lức") || strings.Contains(loc, "ben luc") || strings.Contains(loc, "tân an") || strings.Contains(loc, "trảng bàng") || strings.Contains(loc, "cần giuộc")
	case "hn", "hà nội", "ha noi", "hanoi":
		return strings.Contains(loc, "hà nội") || strings.Contains(loc, "ha noi") || strings.Contains(loc, "hanoi") || containsTokenAware(loc, "hn")
	case "dn", "đà nẵng", "da nang":
		return strings.Contains(loc, "đà nẵng") || strings.Contains(loc, "da nang") || strings.Contains(loc, "danang")
	case "remote":
		return strings.Contains(loc, "remote") || strings.Contains(loc, "từ xa") || containsTokenAware(loc, "wfh")
	default:
		return strings.Contains(loc, key)
	}
}

func containsTokenAware(text, kw string) bool {
	kw = strings.ToLower(strings.TrimSpace(kw))
	if kw == "" {
		return false
	}
	// Short ASCII tokens like "go", "java", "ai", "qa", "c#" need boundary guards
	// so "go" doesn't match "django"/"google" and "java" doesn't match "javascript".
	if len(kw) <= 4 && isASCII(kw) {
		pat := `(^|[^a-z0-9])` + regexp.QuoteMeta(kw) + `($|[^a-z0-9])`
		re, err := regexp.Compile(pat)
		if err == nil {
			return re.MatchString(text)
		}
	}
	return strings.Contains(text, kw)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 128 {
			return false
		}
	}
	return true
}
