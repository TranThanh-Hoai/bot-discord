package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bot-discord/internal/interactions"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

// JobItem represents a single summarized IT job returned by the Python worker or SQLite JobStore.
type JobItem struct {
	URLHash      string   `json:"url_hash"`
	ShortID      string   `json:"short_id"`
	Title        string   `json:"title"`
	URL          string   `json:"url"`
	Source       string   `json:"source"`
	PublishedAt  string   `json:"published_at"`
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
	CreatedAt    string   `json:"created_at"`
}

// JobItemFromRecord converts a storage.JobRecord into a services.JobItem.
func JobItemFromRecord(rec storage.JobRecord) JobItem {
	return JobItem{
		URLHash:      rec.URLHash,
		ShortID:      rec.ShortID,
		Title:        rec.Title,
		URL:          rec.URL,
		Source:       rec.Source,
		PublishedAt:  rec.PublishedAt,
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
		CreatedAt:    rec.CreatedAt,
	}
}

// ScanStats mirrors RunStats emitted by the Python worker.
type ScanStats struct {
	Collected   int `json:"collected"`
	AlreadySeen int `json:"already_seen"`
	FilteredOut int `json:"filtered_out"`
	RejectedAI  int `json:"rejected_ai"`
	AIErrors    int `json:"ai_errors"`
	Notified    int `json:"notified"`
}

// ScanResponse is the JSON payload returned by `search.py --emit-json`.
type ScanResponse struct {
	Stats          ScanStats `json:"stats"`
	Jobs           []JobItem `json:"jobs"`
	SearchProvider string    `json:"search_provider"`
	AIProvider     string    `json:"ai_provider"`
	RSSCount       int       `json:"rss_count"`
}

type recentResponse struct {
	Jobs []JobItem `json:"jobs"`
}

type adviseRequest struct {
	Job       JobItem `json:"job"`
	CVProfile string  `json:"cv_profile"`
}

type adviseResponse struct {
	Advice string `json:"advice"`
	UsedAI bool   `json:"used_ai"`
}

// JobSearchService bridges the Go Discord bot with direct SQLite JobStore reads and the Python AI/Search worker.
type JobSearchService struct {
	pythonBin  string
	scriptPath string
	dbPath     string
	jobStore   *storage.JobStore
	timeout    time.Duration
	log        *slog.Logger
	scanMu     sync.Mutex // guards concurrent web/AI scans only; never blocks SQLite reads!
}

// NewJobSearchService creates a service pointing to the configured Python executable and search.py path.
func NewJobSearchService(pythonBin, scriptPath string, timeoutSeconds int, log *slog.Logger) *JobSearchService {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 120
	}
	return &JobSearchService{
		pythonBin:  pythonBin,
		scriptPath: scriptPath,
		timeout:    time.Duration(timeoutSeconds) * time.Second,
		log:        log,
	}
}

// AttachStore connects a direct pure-Go SQLite JobStore so reads/filters/bookmarks never spawn Python.
func (s *JobSearchService) AttachStore(store *storage.JobStore) {
	if s == nil || store == nil {
		return
	}
	s.jobStore = store
	if store.DBPath() != "" && store.DBPath() != ":memory:" {
		s.dbPath = store.DBPath()
	}
}

// Store returns the attached pure-Go JobStore (may be nil in legacy tests).
func (s *JobSearchService) Store() *storage.JobStore {
	if s == nil {
		return nil
	}
	return s.jobStore
}

// ErrScanInProgress is returned when /scan is triggered while another scan is already running.
var ErrScanInProgress = errors.New("another scan is already in progress")

// Scan executes the Python job worker and returns new matched jobs plus statistics.
func (s *JobSearchService) Scan(ctx context.Context, query string, dryRun bool) (*ScanResponse, error) {
	if !s.scanMu.TryLock() {
		return nil, ErrScanInProgress
	}
	defer s.scanMu.Unlock()

	args := []string{"--emit-json"}
	if s.dbPath != "" {
		args = append(args, "--db", s.dbPath)
	}
	if trimmed := strings.TrimSpace(query); trimmed != "" {
		args = append(args, "--query", trimmed)
	}
	if dryRun {
		args = append(args, "--dry-run")
	}

	out, err := s.runPython(ctx, nil, s.timeout, args...)
	if err != nil {
		return nil, err
	}

	var resp ScanResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, fmt.Errorf("parse worker json: %w", err)
	}
	return &resp, nil
}

// AdviseCV runs the AI CV & Interview Coach for a specific job and candidate profile without blocking on scanMu.
func (s *JobSearchService) AdviseCV(ctx context.Context, job JobItem, cvProfile string) (string, bool, error) {
	payload, err := json.Marshal(adviseRequest{
		Job:       job,
		CVProfile: cvProfile,
	})
	if err != nil {
		return "", false, err
	}

	args := []string{"--advise-json"}
	if s.dbPath != "" {
		args = append(args, "--db", s.dbPath)
	}

	out, err := s.runPython(ctx, payload, 40*time.Second, args...)
	if err != nil {
		return "", false, err
	}

	var resp adviseResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		return "", false, fmt.Errorf("parse advise json: %w", err)
	}
	return resp.Advice, resp.UsedAI, nil
}

// Recent fetches the latest saved jobs directly from Go SQLite (instant, non-blocking), falling back to Python if no store is attached.
func (s *JobSearchService) Recent(ctx context.Context, limit int) ([]JobItem, error) {
	if limit <= 0 {
		limit = 5
	}
	if s.jobStore != nil {
		recs, _, err := s.jobStore.QueryJobs(ctx, storage.JobFilter{Limit: limit})
		if err != nil {
			return nil, err
		}
		items := make([]JobItem, 0, len(recs))
		for _, r := range recs {
			items = append(items, JobItemFromRecord(r))
		}
		return items, nil
	}

	args := []string{"--recent", strconv.Itoa(limit), "--json"}
	if s.dbPath != "" {
		args = append(args, "--db", s.dbPath)
	}
	out, err := s.runPython(ctx, nil, 30*time.Second, args...)
	if err != nil {
		return nil, err
	}

	var resp recentResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, fmt.Errorf("parse recent json: %w", err)
	}
	return resp.Jobs, nil
}

// Stats fetches summary counts directly from Go SQLite (instant, non-blocking), falling back to Python if no store is attached.
func (s *JobSearchService) Stats(ctx context.Context) (map[string]int, error) {
	if s.jobStore != nil {
		sum, err := s.jobStore.GetStats(ctx)
		if err != nil {
			return nil, err
		}
		stats := make(map[string]int, len(sum.ByStatus)+3)
		for k, v := range sum.ByStatus {
			stats[k] = v
		}
		stats["total"] = sum.Total
		stats["bookmarks"] = sum.TotalBookmarks
		stats["subscribers"] = sum.ActiveSubscribers
		return stats, nil
	}

	args := []string{"--stats", "--json"}
	if s.dbPath != "" {
		args = append(args, "--db", s.dbPath)
	}
	out, err := s.runPython(ctx, nil, 30*time.Second, args...)
	if err != nil {
		return nil, err
	}

	var stats map[string]int
	if err := json.Unmarshal(out, &stats); err != nil {
		return nil, fmt.Errorf("parse stats json: %w", err)
	}
	return stats, nil
}

func (s *JobSearchService) runPython(
	ctx context.Context,
	stdinData []byte,
	timeout time.Duration,
	extraArgs ...string,
) ([]byte, error) {
	absScript, err := filepath.Abs(s.scriptPath)
	if err != nil {
		absScript = s.scriptPath
	}
	if timeout <= 0 {
		timeout = s.timeout
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := append([]string{absScript}, extraArgs...)
	cmd := exec.CommandContext(runCtx, s.pythonBin, args...)
	if len(stdinData) > 0 {
		cmd.Stdin = bytes.NewReader(stdinData)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return nil, fmt.Errorf("python worker failed (%w): %s", err, errMsg)
		}
		return nil, fmt.Errorf("python worker failed: %w", err)
	}

	if errOut := strings.TrimSpace(stderr.String()); errOut != "" && s.log != nil {
		s.log.Debug("python worker logs", "output", errOut)
	}
	return stdout.Bytes(), nil
}

// BuildJobEmbed converts a JobItem into a rich Discord embed card.
func BuildJobEmbed(job JobItem) *discordgo.MessageEmbed {
	level := job.Level
	if level == "" {
		level = "IT"
	}
	role := job.Role
	if role == "" {
		role = job.Title
	}
	company := job.Company
	if company == "" {
		company = "Xem trong link"
	}

	title := truncateText(fmt.Sprintf("[%s] %s — %s", level, role, company), 256)
	stack := "Chưa rõ"
	if len(job.TechStack) > 0 {
		stack = strings.Join(job.TechStack, ", ")
	}
	location := job.Location
	if location == "" {
		location = "Chưa rõ"
	}
	if job.WorkMode != "" && !strings.Contains(strings.ToLower(location), strings.ToLower(job.WorkMode)) {
		location = fmt.Sprintf("%s • %s", location, job.WorkMode)
	}

	reqs := job.Requirements
	if reqs == "" {
		reqs = "Xem chi tiết trong link"
	}
	benefits := job.Benefits
	if benefits == "" {
		benefits = "Chưa đề cập"
	}

	var bannerParts []string
	if job.Salary != "" {
		bannerParts = append(bannerParts, fmt.Sprintf("💰 **Lương/Trợ cấp:** %s", job.Salary))
	}
	if job.Deadline != "" {
		bannerParts = append(bannerParts, fmt.Sprintf("⏰ **Hạn nộp:** %s", job.Deadline))
	}
	description := strings.Join(bannerParts, "  •  ")

	summaryMode := "Rule Summary"
	if job.UsedAI {
		summaryMode = "AI Summary"
	}
	footerParts := []string{fmt.Sprintf("Nguồn: %s", job.Source)}
	if job.PublishedAt != "" {
		footerParts = append(footerParts, fmt.Sprintf("Đăng: %s", truncateText(job.PublishedAt, 25)))
	}
	footerParts = append(footerParts, summaryMode)
	if job.ShortID != "" {
		footerParts = append(footerParts, fmt.Sprintf("ID: %s", job.ShortID))
	}

	return &discordgo.MessageEmbed{
		Title:       title,
		URL:         job.URL,
		Description: description,
		Color:       ScoreColor(job.Score),
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Tech Stack", Value: truncateText(stack, 1024), Inline: true},
			{Name: "Địa điểm", Value: truncateText(location, 1024), Inline: true},
			{Name: "Độ phù hợp", Value: fmt.Sprintf("%s %d/10", ScoreBadge(job.Score), job.Score), Inline: true},
			{Name: "Yêu cầu chính", Value: truncateText(reqs, 1024), Inline: false},
			{Name: "Quyền lợi / Ghi chú", Value: truncateText(benefits, 1024), Inline: false},
		},
		Footer: &discordgo.MessageEmbedFooter{
			Text: strings.Join(footerParts, " | "),
		},
	}
}

// BuildJobCardComponents returns interactive action buttons (Save, Applied, AI CV Advice, Report, Apply Link) for a job card.
func BuildJobCardComponents(shortID, jobURL string) []discordgo.MessageComponent {
	if shortID == "" {
		if strings.HasPrefix(jobURL, "http") {
			return []discordgo.MessageComponent{
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.Button{
							Label: "🔗 Mở link ứng tuyển",
							Style: discordgo.LinkButton,
							URL:   jobURL,
						},
					},
				},
			}
		}
		return nil
	}

	buttons := []discordgo.MessageComponent{
		discordgo.Button{
			CustomID: interactions.BuildCustomID("job", "act", "save", shortID),
			Label:    "⭐ Lưu tin",
			Style:    discordgo.SecondaryButton,
		},
		discordgo.Button{
			CustomID: interactions.BuildCustomID("job", "act", "apply", shortID),
			Label:    "📨 Đã Apply",
			Style:    discordgo.SuccessButton,
		},
		discordgo.Button{
			CustomID: interactions.BuildCustomID("job", "act", "ai", shortID),
			Label:    "🤖 Gợi ý CV & PV",
			Style:    discordgo.PrimaryButton,
		},
		discordgo.Button{
			CustomID: interactions.BuildCustomID("job", "act", "report", shortID),
			Label:    "🚫 Báo hết hạn",
			Style:    discordgo.DangerButton,
		},
	}
	if strings.HasPrefix(jobURL, "http") {
		buttons = append(buttons, discordgo.Button{
			Label: "🔗 Ứng tuyển",
			Style: discordgo.LinkButton,
			URL:   jobURL,
		})
	}

	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: buttons},
	}
}

// NextScheduledRun calculates the earliest upcoming run time from a list of "HH:MM" strings.
func NextScheduledRun(now time.Time, dailyTimes []string) (time.Time, error) {
	if len(dailyTimes) == 0 {
		return time.Time{}, errors.New("no daily schedule times configured")
	}

	var next time.Time
	found := false

	for _, raw := range dailyTimes {
		parts := strings.Split(strings.TrimSpace(raw), ":")
		if len(parts) != 2 {
			return time.Time{}, fmt.Errorf("invalid HH:MM schedule %q", raw)
		}
		hour, err1 := strconv.Atoi(parts[0])
		min, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil || hour < 0 || hour > 23 || min < 0 || min > 59 {
			return time.Time{}, fmt.Errorf("invalid HH:MM schedule %q", raw)
		}

		candidate := time.Date(now.Year(), now.Month(), now.Day(), hour, min, 0, 0, now.Location())
		if !candidate.After(now) {
			candidate = candidate.Add(24 * time.Hour)
		}
		if !found || candidate.Before(next) {
			next = candidate
			found = true
		}
	}

	return next, nil
}

// StartDailyScheduler launches a background loop that scans and posts daily job reports to channelID.
func (s *JobSearchService) StartDailyScheduler(
	ctx context.Context,
	session *discordgo.Session,
	channelID string,
	dailyTimes []string,
) {
	if channelID == "" {
		s.log.Warn("DISCORD_JOB_CHANNEL_ID is empty; daily automatic job reports disabled")
		return
	}
	if len(dailyTimes) == 0 {
		s.log.Warn("JOB_DAILY_TIMES is empty; daily automatic job reports disabled")
		return
	}

	go func() {
		for {
			now := time.Now()
			nextRun, err := NextScheduledRun(now, dailyTimes)
			if err != nil {
				s.log.Error("invalid daily schedule; stopping scheduler", "error", err)
				return
			}

			wait := time.Until(nextRun)
			s.log.Info("scheduled next daily job scan",
				"next_run", nextRun.Format("2006-01-02 15:04:05"),
				"channel_id", channelID,
			)

			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}

			s.runAndPostDaily(ctx, session, channelID)
		}
	}()
}

func (s *JobSearchService) runAndPostDaily(
	ctx context.Context,
	session *discordgo.Session,
	channelID string,
) {
	s.log.Info("starting daily job scan", "channel_id", channelID)
	res, err := s.Scan(ctx, "", false)
	if err != nil {
		s.log.Error("daily job scan failed", "error", err)
		_, _ = session.ChannelMessageSend(
			channelID,
			fmt.Sprintf("⚠️ Quét tin tuyển dụng hằng ngày gặp lỗi: `%v`", err),
		)
		return
	}

	nowStr := time.Now().Format("02/01 15:04")
	if len(res.Jobs) == 0 {
		_, _ = session.ChannelMessageSend(
			channelID,
			fmt.Sprintf(
				"📅 **Báo cáo tìm việc hằng ngày (%s)**: Không có tin Intern/Fresher IT mới nào đạt ngưỡng (thu thập %d, trùng %d, lọc loại %d).",
				nowStr,
				res.Stats.Collected,
				res.Stats.AlreadySeen,
				res.Stats.FilteredOut+res.Stats.RejectedAI,
			),
		)
		return
	}

	// Sort jobs highest score first
	sortedJobs := append([]JobItem(nil), res.Jobs...)
	sort.SliceStable(sortedJobs, func(i, j int) bool {
		return sortedJobs[i].Score > sortedJobs[j].Score
	})

	// Build clean digest summary embed for the main channel
	topLimit := 3
	if len(sortedJobs) < topLimit {
		topLimit = len(sortedJobs)
	}
	var topLines []string
	for idx := 0; idx < topLimit; idx++ {
		j := sortedJobs[idx]
		comp := j.Company
		if comp == "" || comp == "Xem trong link" {
			comp = j.Location
		}
		topLines = append(topLines, fmt.Sprintf(
			"%d. %s **[%s] %s** — *%s* (`%d/10`) • [Xem JD](%s)",
			idx+1, ScoreBadge(j.Score), nonEmpty(j.Level, "IT"), nonEmpty(j.Role, j.Title), nonEmpty(comp, "IT"), j.Score, j.URL,
		))
	}

	digestEmbed := &discordgo.MessageEmbed{
		Title: fmt.Sprintf("📅 Báo Cáo Tuyển Dụng Intern/Fresher IT (%s)", nowStr),
		Description: fmt.Sprintf(
			"Tìm thấy **%d tin mới** phù hợp! Chi tiết từng tin kèm nút **Lưu / Đã Apply / Gợi ý CV** được đăng gọn trong Thread bên dưới.\n\n**🔥 Nổi bật nhất đợt này:**\n%s",
			len(sortedJobs),
			strings.Join(topLines, "\n"),
		),
		Color: 0x2ECC71,
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf(
				"Thu thập: %d | Trùng: %d | Lọc loại: %d | Gõ /job list để lọc theo Stack & Khu vực",
				res.Stats.Collected, res.Stats.AlreadySeen, res.Stats.FilteredOut+res.Stats.RejectedAI,
			),
		},
	}

	headerMsg, err := session.ChannelMessageSendEmbed(channelID, digestEmbed)
	targetChannelID := channelID
	if err == nil && headerMsg != nil {
		threadName := fmt.Sprintf("📅 Việc làm IT %s (%d tin)", time.Now().Format("02/01 15:04"), len(sortedJobs))
		if thread, tErr := session.MessageThreadStartComplex(channelID, headerMsg.ID, &discordgo.ThreadStart{
			Name:                truncateText(threadName, 95),
			AutoArchiveDuration: 1440,
		}); tErr == nil && thread != nil {
			targetChannelID = thread.ID
		} else if tErr != nil {
			s.log.Warn("could not create daily job thread, posting in channel", "error", tErr)
		}
	}

	for _, job := range sortedJobs {
		if ctx.Err() != nil {
			return
		}
		_, sendErr := session.ChannelMessageSendComplex(targetChannelID, &discordgo.MessageSend{
			Embeds:     []*discordgo.MessageEmbed{BuildJobEmbed(job)},
			Components: BuildJobCardComponents(job.ShortID, job.URL),
		})
		if sendErr != nil {
			s.log.Error("failed to send job embed", "url", job.URL, "error", sendErr)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(350 * time.Millisecond):
		}
	}

	s.notifySubscribers(ctx, session, targetChannelID, sortedJobs)
}

func (s *JobSearchService) notifySubscribers(
	ctx context.Context,
	session *discordgo.Session,
	threadOrChannelID string,
	jobs []JobItem,
) {
	if s.jobStore == nil || len(jobs) == 0 {
		return
	}

	channelMentions := make(map[string]int)
	dmJobsByUser := make(map[string][]JobItem)

	for _, item := range jobs {
		rec := storage.JobRecord{
			URLHash:      item.URLHash,
			ShortID:      item.ShortID,
			Title:        item.Title,
			URL:          item.URL,
			Role:         item.Role,
			Company:      item.Company,
			Level:        item.Level,
			Location:     item.Location,
			TechStack:    item.TechStack,
			Requirements: item.Requirements,
			WorkMode:     item.WorkMode,
			Score:        item.Score,
		}
		subs, err := s.jobStore.MatchSubscribersForJob(ctx, rec)
		if err != nil {
			continue
		}
		for _, sub := range subs {
			if sub.NotifyDM {
				dmJobsByUser[sub.UserID] = append(dmJobsByUser[sub.UserID], item)
			} else {
				channelMentions[sub.UserID]++
			}
		}
	}

	if len(channelMentions) > 0 {
		var parts []string
		for uid, cnt := range channelMentions {
			parts = append(parts, fmt.Sprintf("<@%s> (`%d` tin)", uid, cnt))
		}
		sort.Strings(parts)
		_, _ = session.ChannelMessageSend(
			threadOrChannelID,
			"🔔 **Thông báo theo hồ sơ đăng ký (`/job subscribe`):** "+strings.Join(parts, ", "),
		)
	}

	for uid, matched := range dmJobsByUser {
		if ctx.Err() != nil {
			return
		}
		dmCh, err := session.UserChannelCreate(uid)
		if err != nil || dmCh == nil {
			continue
		}
		limit := len(matched)
		if limit > 5 {
			limit = 5
		}
		var lines []string
		for i := 0; i < limit; i++ {
			j := matched[i]
			lines = append(lines, fmt.Sprintf("• %s **[%s] %s** — *%s* (`%d/10`): <%s>",
				ScoreBadge(j.Score), nonEmpty(j.Level, "IT"), nonEmpty(j.Role, j.Title), nonEmpty(j.Company, "IT"), j.Score, j.URL))
		}
		_, _ = session.ChannelMessageSend(
			dmCh.ID,
			fmt.Sprintf("📬 **Có %d tin tuyển dụng mới khớp với đăng ký của bạn:**\n%s\n*(Dùng `/job subscribe` trên server để chỉnh bộ lọc hoặc tắt DM)*",
				len(matched), strings.Join(lines, "\n")),
		)
	}
}

// ScoreColor returns a Discord embed color integer matching the 1-10 job fit score.
func ScoreColor(score int) int {
	switch {
	case score >= 8:
		return 0x2ECC71
	case score >= 5:
		return 0x3498DB
	default:
		return 0xF39C12
	}
}

// ScoreBadge returns a visual indicator dot for a 1-10 job score.
func ScoreBadge(score int) string {
	switch {
	case score >= 8:
		return "🟢"
	case score >= 6:
		return "🔵"
	default:
		return "🟡"
	}
}

func nonEmpty(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}

func truncateText(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	if limit <= 3 {
		return string(runes[:limit])
	}
	return strings.TrimSpace(string(runes[:limit-3])) + "..."
}
