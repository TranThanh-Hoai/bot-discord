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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

// JobItem represents a single summarized IT job returned by the Python worker.
type JobItem struct {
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
	Reason       string   `json:"reason"`
	Score        int      `json:"score"`
	UsedAI       bool     `json:"used_ai"`
}

// ScanStats mirrors RunStats emitted by the Python worker.
type ScanStats struct {
	Collected   int `json:"collected"`
	AlreadySeen int `json:"already_seen"`
	FilteredOut int `json:"filtered_out"`
	RejectedAI  int `json:"rejected_ai"`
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

// JobSearchService bridges the Go Discord bot with the Python AI/Search worker.
type JobSearchService struct {
	pythonBin  string
	scriptPath string
	timeout    time.Duration
	log        *slog.Logger
	mu         sync.Mutex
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

// ErrScanInProgress is returned when /scan is triggered while another scan is already running.
var ErrScanInProgress = errors.New("another scan is already in progress")

// Scan executes the Python job worker and returns new matched jobs plus statistics.
func (s *JobSearchService) Scan(ctx context.Context, query string, dryRun bool) (*ScanResponse, error) {
	if !s.mu.TryLock() {
		return nil, ErrScanInProgress
	}
	defer s.mu.Unlock()

	args := []string{"--emit-json"}
	if trimmed := strings.TrimSpace(query); trimmed != "" {
		args = append(args, "--query", trimmed)
	}
	if dryRun {
		args = append(args, "--dry-run")
	}

	out, err := s.runPython(ctx, args...)
	if err != nil {
		return nil, err
	}

	var resp ScanResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, fmt.Errorf("parse worker json: %w", err)
	}
	return &resp, nil
}

// Recent fetches the latest saved jobs from the SQLite database via the Python worker.
func (s *JobSearchService) Recent(ctx context.Context, limit int) ([]JobItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if limit <= 0 {
		limit = 5
	}
	out, err := s.runPython(ctx, "--recent", strconv.Itoa(limit), "--json")
	if err != nil {
		return nil, err
	}

	var resp recentResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, fmt.Errorf("parse recent json: %w", err)
	}
	return resp.Jobs, nil
}

// Stats fetches summary counts from the SQLite database via the Python worker.
func (s *JobSearchService) Stats(ctx context.Context) (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	out, err := s.runPython(ctx, "--stats", "--json")
	if err != nil {
		return nil, err
	}

	var stats map[string]int
	if err := json.Unmarshal(out, &stats); err != nil {
		return nil, fmt.Errorf("parse stats json: %w", err)
	}
	return stats, nil
}

func (s *JobSearchService) runPython(ctx context.Context, extraArgs ...string) ([]byte, error) {
	absScript, err := filepath.Abs(s.scriptPath)
	if err != nil {
		absScript = s.scriptPath
	}

	runCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	args := append([]string{absScript}, extraArgs...)
	cmd := exec.CommandContext(runCtx, s.pythonBin, args...)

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
	reqs := job.Requirements
	if reqs == "" {
		reqs = "Xem chi tiết trong link"
	}
	benefits := job.Benefits
	if benefits == "" {
		benefits = "Chưa đề cập"
	}

	summaryMode := "Rule Summary"
	if job.UsedAI {
		summaryMode = "AI Summary"
	}
	footerParts := []string{fmt.Sprintf("Nguồn: %s", job.Source)}
	if job.PublishedAt != "" {
		footerParts = append(footerParts, fmt.Sprintf("Đăng: %s", truncateText(job.PublishedAt, 25)))
	}
	footerParts = append(footerParts, summaryMode)

	return &discordgo.MessageEmbed{
		Title: title,
		URL:   job.URL,
		Color: scoreColor(job.Score),
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Tech Stack", Value: truncateText(stack, 1024), Inline: true},
			{Name: "Địa điểm", Value: truncateText(location, 1024), Inline: true},
			{Name: "Độ phù hợp", Value: fmt.Sprintf("%d/10", job.Score), Inline: true},
			{Name: "Yêu cầu chính", Value: truncateText(reqs, 1024), Inline: false},
			{Name: "Quyền lợi / Ghi chú", Value: truncateText(benefits, 1024), Inline: false},
		},
		Footer: &discordgo.MessageEmbedFooter{
			Text: strings.Join(footerParts, " | "),
		},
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

	if len(res.Jobs) == 0 {
		_, _ = session.ChannelMessageSend(
			channelID,
			fmt.Sprintf(
				"📅 **Báo cáo tìm việc hằng ngày (%s)**: Không có tin Intern/Fresher IT mới nào đạt ngưỡng (đã quét %d tin, trùng %d, lọc loại %d).",
				time.Now().Format("02/01 15:04"),
				res.Stats.Collected,
				res.Stats.AlreadySeen,
				res.Stats.FilteredOut+res.Stats.RejectedAI,
			),
		)
		return
	}

	_, _ = session.ChannelMessageSend(
		channelID,
		fmt.Sprintf(
			"📅 **Báo cáo tìm việc hằng ngày (%s)**: Tìm thấy **%d tin mới** phù hợp!",
			time.Now().Format("02/01 15:04"),
			len(res.Jobs),
		),
	)

	for _, job := range res.Jobs {
		if ctx.Err() != nil {
			return
		}
		if _, err := session.ChannelMessageSendEmbed(channelID, BuildJobEmbed(job)); err != nil {
			s.log.Error("failed to send job embed", "url", job.URL, "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(350 * time.Millisecond):
		}
	}
}

func scoreColor(score int) int {
	switch {
	case score >= 8:
		return 0x2ECC71
	case score >= 5:
		return 0x3498DB
	default:
		return 0xF39C12
	}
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
