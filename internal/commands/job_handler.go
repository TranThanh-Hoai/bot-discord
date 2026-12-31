package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"bot-discord/internal/config"
	"bot-discord/internal/interactions"
	"bot-discord/internal/rpg/cooldown"
	"bot-discord/internal/services"
	"bot-discord/internal/storage"
	"github.com/bwmarrin/discordgo"
)

const (
	jobBrowsePageSize = 5
	jobSavedPageSize  = 5
	jobDBTimeout      = 10 * time.Second
)

// JobHandler coordinates all IT job search slash commands, filter menus, bookmark buttons, and AI CV modals.
type JobHandler struct {
	jobSvc    *services.JobSearchService
	store     *storage.JobStore
	cooldowns *cooldown.Manager
	cfg       *config.Config
	log       *slog.Logger
}

// NewJobHandler constructs a JobHandler with direct SQLite access, Python worker service, and cooldowns.
func NewJobHandler(
	jobSvc *services.JobSearchService,
	store *storage.JobStore,
	cooldowns *cooldown.Manager,
	cfg *config.Config,
	log *slog.Logger,
) *JobHandler {
	if log == nil {
		log = slog.Default()
	}
	if cfg == nil {
		cfg = &config.Config{JobScanCooldownSeconds: 180}
	}
	return &JobHandler{
		jobSvc:    jobSvc,
		store:     store,
		cooldowns: cooldowns,
		cfg:       cfg,
		log:       log,
	}
}

// Commands returns the unified /job command suite plus backward-compatible /jobs, /scan, /stats aliases.
func (h *JobHandler) Commands() []Command {
	if h == nil || h.jobSvc == nil {
		return nil
	}
	return []Command{
		h.cmdJobGroup(),
		h.cmdJobsAlias(),
		h.cmdScanAlias(),
		h.cmdStatsAlias(),
	}
}

// RegisterInteractions binds all job component and modal handlers to the Discord interaction router.
func (h *JobHandler) RegisterInteractions(router *interactions.Router) {
	if h == nil || router == nil {
		return
	}
	router.HandleComponentPrefix("job:br:", h.handleBrowseInteraction)
	router.HandleComponentPrefix("job:act:", h.handleCardAction)
	router.HandleComponentPrefix("job:saved:", h.handleSavedInteraction)
	router.HandleComponentPrefix("job:sub:", h.handleSubscribeInteraction)
	router.HandleModalPrefix("job:modal:ai:", h.handleAICVModalSubmit)
	router.HandleModalPrefix("job:modal:note:", h.handleNoteModalSubmit)
	router.HandleModal("job:modal:cvprofile", h.handleProfileModalSubmit)
}

func (h *JobHandler) cmdJobGroup() Command {
	minScoreVal := 5.0
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "job",
			Description: "Hệ thống tìm việc Intern/Fresher IT thông minh (Lọc tin, Lưu tin, Đăng ký & AI CV)",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "list",
					Description: "Duyệt & lọc tương tác danh sách tin Intern/Fresher IT",
					Options:     jobListCommandOptions(),
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "scan",
					Description: "Quét ngay tin tuyển dụng mới từ RSS, GitHub VN & Search API",
					Options: []*discordgo.ApplicationCommandOption{
						{
							Type:        discordgo.ApplicationCommandOptionString,
							Name:        "query",
							Description: "Từ khóa bổ sung (vd: golang, java, python, react)",
							Required:    false,
						},
						{
							Type:        discordgo.ApplicationCommandOptionBoolean,
							Name:        "dry_run",
							Description: "Chạy thử không lưu vào cơ sở dữ liệu",
							Required:    false,
						},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "saved",
					Description: "Xem sổ tay tin tuyển dụng bạn đã Lưu / Đã Apply",
					Options: []*discordgo.ApplicationCommandOption{
						{
							Type:        discordgo.ApplicationCommandOptionString,
							Name:        "status",
							Description: "Lọc theo trạng thái ứng tuyển",
							Required:    false,
							Choices: []*discordgo.ApplicationCommandOptionChoice{
								{Name: "Tất cả", Value: "all"},
								{Name: "⭐ Đã lưu (Chưa nộp)", Value: storage.BookmarkStateSaved},
								{Name: "📨 Đã Apply", Value: storage.BookmarkStateApplied},
							},
						},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "subscribe",
					Description: "Cài đặt nhận thông báo việc làm phù hợp & lưu hồ sơ CV cá nhân",
					Options: []*discordgo.ApplicationCommandOption{
						{
							Type:        discordgo.ApplicationCommandOptionString,
							Name:        "stacks",
							Description: "Tech stack quan tâm, cách nhau dấu phẩy (vd: go, python, node) — để trống = tất cả",
							Required:    false,
						},
						{
							Type:        discordgo.ApplicationCommandOptionString,
							Name:        "levels",
							Description: "Cấp bậc quan tâm",
							Required:    false,
							Choices: []*discordgo.ApplicationCommandOptionChoice{
								{Name: "Tất cả (Intern / Fresher / Junior)", Value: "all"},
								{Name: "Chỉ Intern / Thực tập", Value: "intern"},
								{Name: "Intern & Fresher", Value: "intern,fresher"},
								{Name: "Fresher & Junior", Value: "fresher,junior"},
							},
						},
						{
							Type:        discordgo.ApplicationCommandOptionString,
							Name:        "locations",
							Description: "Khu vực (vd: hn, hcm, dn, remote) — để trống = tất cả",
							Required:    false,
						},
						{
							Type:        discordgo.ApplicationCommandOptionInteger,
							Name:        "min_score",
							Description: "Điểm phù hợp tối thiểu để nhận thông báo (5-10, mặc định 7)",
							Required:    false,
							MinValue:    &minScoreVal,
							MaxValue:    10,
						},
						{
							Type:        discordgo.ApplicationCommandOptionBoolean,
							Name:        "dm",
							Description: "Nhận tin nhắn riêng (DM) thay vì tag trong Thread hằng ngày",
							Required:    false,
						},
					},
				},
				{
					Type:        discordgo.ApplicationCommandOptionSubCommand,
					Name:        "stats",
					Description: "Xem thống kê hệ thống tìm việc & lịch báo cáo hằng ngày",
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			opts := i.ApplicationCommandData().Options
			if len(opts) == 0 {
				h.executeBrowse(s, i, nil)
				return
			}
			sub := opts[0]
			switch sub.Name {
			case "list":
				h.executeBrowse(s, i, sub.Options)
			case "scan":
				h.executeScan(s, i, sub.Options)
			case "saved":
				h.executeSaved(s, i, sub.Options)
			case "subscribe":
				h.executeSubscribe(s, i, sub.Options)
			case "stats":
				h.executeStats(s, i)
			}
		},
	}
}

func jobListCommandOptions() []*discordgo.ApplicationCommandOption {
	return []*discordgo.ApplicationCommandOption{
		{
			Type:        discordgo.ApplicationCommandOptionString,
			Name:        "stack",
			Description: "Lọc theo nhóm công nghệ",
			Required:    false,
			Choices: []*discordgo.ApplicationCommandOptionChoice{
				{Name: "Tất cả Stack", Value: "all"},
				{Name: "Go / Golang", Value: "go"},
				{Name: "Python", Value: "python"},
				{Name: "Java / Spring", Value: "java"},
				{Name: "Node.js / TypeScript", Value: "node"},
				{Name: ".NET / C#", Value: "dotnet"},
				{Name: "PHP", Value: "php"},
				{Name: "Frontend (React / Vue / Angular)", Value: "frontend"},
				{Name: "Mobile (Flutter / Android / iOS)", Value: "mobile"},
				{Name: "Data / AI", Value: "data"},
				{Name: "DevOps / Cloud", Value: "devops"},
				{Name: "QA / Tester", Value: "qa"},
			},
		},
		{
			Type:        discordgo.ApplicationCommandOptionString,
			Name:        "level",
			Description: "Lọc theo cấp bậc",
			Required:    false,
			Choices: []*discordgo.ApplicationCommandOptionChoice{
				{Name: "Tất cả cấp bậc", Value: "all"},
				{Name: "Intern / Thực tập", Value: "intern"},
				{Name: "Fresher / Mới ra trường", Value: "fresher"},
				{Name: "Junior", Value: "junior"},
			},
		},
		{
			Type:        discordgo.ApplicationCommandOptionString,
			Name:        "location",
			Description: "Lọc theo khu vực",
			Required:    false,
			Choices: []*discordgo.ApplicationCommandOptionChoice{
				{Name: "Tất cả khu vực", Value: "all"},
				{Name: "TP.HCM", Value: "hcm"},
				{Name: "Tây Ninh / Long An", Value: "tayninh"},
				{Name: "Remote", Value: "remote"},
				{Name: "Hà Nội", Value: "hn"},
				{Name: "Đà Nẵng", Value: "dn"},
			},
		},
		{
			Type:        discordgo.ApplicationCommandOptionString,
			Name:        "keyword",
			Description: "Từ khóa tìm nhanh (tên công ty, kỹ năng...)",
			Required:    false,
		},
	}
}

func (h *JobHandler) cmdJobsAlias() Command {
	minVal := 1.0
	opts := append(jobListCommandOptions(), &discordgo.ApplicationCommandOption{
		Type:        discordgo.ApplicationCommandOptionInteger,
		Name:        "limit",
		Description: "Chế độ cũ: số tin hiển thị (bỏ trống để mở bảng lọc tương tác)",
		Required:    false,
		MinValue:    &minVal,
		MaxValue:    10,
	})
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "jobs",
			Description: "Duyệt & lọc tương tác các tin Intern/Fresher IT mới nhất (tương đương /job list)",
			Options:     opts,
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			h.executeBrowse(s, i, i.ApplicationCommandData().Options)
		},
	}
}

func (h *JobHandler) cmdScanAlias() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "scan",
			Description: "Quét ngay tin tuyển dụng Intern/Fresher IT mới (tương đương /job scan)",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionString,
					Name:        "query",
					Description: "Từ khóa bổ sung (vd: golang, java, python)",
					Required:    false,
				},
				{
					Type:        discordgo.ApplicationCommandOptionBoolean,
					Name:        "dry_run",
					Description: "Chạy thử không lưu vào SQLite",
					Required:    false,
				},
			},
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			h.executeScan(s, i, i.ApplicationCommandData().Options)
		},
	}
}

func (h *JobHandler) cmdStatsAlias() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "stats",
			Description: "Xem thống kê tin tuyển dụng & lịch báo cáo hằng ngày (tương đương /job stats)",
		},
		Execute: func(s *discordgo.Session, i *discordgo.InteractionCreate) {
			h.executeStats(s, i)
		},
	}
}

// ============================================================================
// 1. Interactive Job Browser (/job list & /jobs)
// ============================================================================

type jobBrowseState struct {
	Stack    string
	Level    string
	Location string
	MinScore int
	Page     int
	Keyword  string
}

func defaultBrowseState() jobBrowseState {
	return jobBrowseState{
		Stack:    "all",
		Level:    "all",
		Location: "all",
		MinScore: 0,
		Page:     0,
	}
}

func encodeBrowseCustomID(action string, st jobBrowseState) string {
	stack := nonEmptyStr(st.Stack, "all")
	lvl := nonEmptyStr(st.Level, "all")
	loc := nonEmptyStr(st.Location, "all")
	kw := strings.ReplaceAll(strings.TrimSpace(st.Keyword), ":", " ")
	kw = truncateRunes(kw, 18)
	return interactions.BuildCustomID(
		"job", "br", action,
		stack, lvl, loc,
		strconv.Itoa(st.MinScore),
		strconv.Itoa(st.Page),
		kw,
	)
}

func decodeBrowseCustomID(customID string) (string, jobBrowseState) {
	parts := interactions.ParseCustomID(customID)
	st := defaultBrowseState()
	if len(parts) < 3 {
		return "", st
	}
	action := parts[2]
	if len(parts) > 3 && parts[3] != "" {
		st.Stack = parts[3]
	}
	if len(parts) > 4 && parts[4] != "" {
		st.Level = parts[4]
	}
	if len(parts) > 5 && parts[5] != "" {
		st.Location = parts[5]
	}
	if len(parts) > 6 {
		st.MinScore, _ = strconv.Atoi(parts[6])
	}
	if len(parts) > 7 {
		st.Page, _ = strconv.Atoi(parts[7])
		if st.Page < 0 {
			st.Page = 0
		}
	}
	if len(parts) > 8 {
		st.Keyword = strings.Join(parts[8:], " ")
	}
	return action, st
}

func (h *JobHandler) executeBrowse(
	s *discordgo.Session,
	i *discordgo.InteractionCreate,
	opts []*discordgo.ApplicationCommandInteractionDataOption,
) {
	st := defaultBrowseState()
	for _, opt := range opts {
		switch opt.Name {
		case "stack":
			st.Stack = opt.StringValue()
		case "level":
			st.Level = opt.StringValue()
		case "location":
			st.Location = opt.StringValue()
		case "keyword":
			st.Keyword = strings.TrimSpace(opt.StringValue())
		}
	}

	if h.store == nil {
		// Legacy fallback when no direct SQLite store is attached
		Jobs(h.jobSvc, h.log).Execute(s, i)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	defer cancel()

	viewerID := ""
	if u := interactionUser(i); u != nil {
		viewerID = u.ID
	}
	embed, comps, err := h.buildBrowseView(ctx, st, viewerID)
	if err != nil {
		h.respondJobEphemeral(s, i, fmt.Sprintf("❌ Không thể tải danh sách việc làm: `%v`", err))
		return
	}
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: comps,
		},
	})
}

func (h *JobHandler) handleBrowseInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if h.store == nil {
		h.respondJobEphemeral(s, i, "❌ Kho dữ liệu việc làm chưa sẵn sàng.")
		return
	}
	data := i.MessageComponentData()
	action, st := decodeBrowseCustomID(data.CustomID)

	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	defer cancel()

	if action == "pick" {
		if len(data.Values) == 0 {
			return
		}
		shortID := data.Values[0]
		rec, err := h.store.GetJobByShortID(ctx, shortID)
		if err != nil {
			h.respondJobEphemeral(s, i, "❌ Không tìm thấy tin tuyển dụng này (có thể đã bị xóa).")
			return
		}
		item := services.JobItemFromRecord(*rec)
		embed := services.BuildJobEmbed(item)
		comps := buildDetailedCardComponents(*rec)
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Embeds:     []*discordgo.MessageEmbed{embed},
				Components: comps,
				Flags:      discordgo.MessageFlagsEphemeral,
			},
		})
		return
	}

	switch action {
	case "prev":
		if st.Page > 0 {
			st.Page--
		}
	case "next":
		st.Page++
	case "stack":
		if len(data.Values) > 0 {
			st.Stack = data.Values[0]
			st.Page = 0
		}
	case "filter":
		if len(data.Values) > 0 {
			applyQuickFilterValue(&st, data.Values[0])
			st.Page = 0
		}
	case "reset":
		st = defaultBrowseState()
	case "refresh":
		// keep current state & reload
	default:
		return
	}

	viewerID := ""
	if u := interactionUser(i); u != nil {
		viewerID = u.ID
	}
	embed, comps, err := h.buildBrowseView(ctx, st, viewerID)
	if err != nil {
		h.respondJobEphemeral(s, i, fmt.Sprintf("❌ Lỗi tải dữ liệu: `%v`", err))
		return
	}
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: comps,
		},
	})
}

func applyQuickFilterValue(st *jobBrowseState, val string) {
	switch val {
	case "reset":
		st.Level = "all"
		st.Location = "all"
		st.MinScore = 0
	case "lvl_intern":
		st.Level = "intern"
	case "lvl_fresher":
		st.Level = "fresher"
	case "lvl_all":
		st.Level = "all"
	case "loc_hcm":
		st.Location = "hcm"
	case "loc_tayninh":
		st.Location = "tayninh"
	case "loc_hn":
		st.Location = "hn"
	case "loc_dn":
		st.Location = "dn"
	case "loc_remote":
		st.Location = "remote"
	case "loc_all":
		st.Location = "all"
	case "score_8":
		if st.MinScore >= 8 {
			st.MinScore = 0
		} else {
			st.MinScore = 8
		}
	}
}

func (h *JobHandler) buildBrowseView(
	ctx context.Context,
	st jobBrowseState,
	viewerUserID string,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent, error) {
	filter := storage.JobFilter{
		Stack:        st.Stack,
		Level:        st.Level,
		Location:     st.Location,
		MinScore:     st.MinScore,
		Keyword:      st.Keyword,
		ViewerUserID: viewerUserID,
		Limit:        jobBrowsePageSize,
		Offset:       st.Page * jobBrowsePageSize,
	}
	jobs, total, err := h.store.QueryJobs(ctx, filter)
	if err != nil {
		return nil, nil, err
	}

	totalPages := 1
	if total > 0 {
		totalPages = (total + jobBrowsePageSize - 1) / jobBrowsePageSize
	}
	if st.Page >= totalPages {
		st.Page = totalPages - 1
		filter.Offset = st.Page * jobBrowsePageSize
		jobs, total, err = h.store.QueryJobs(ctx, filter)
		if err != nil {
			return nil, nil, err
		}
	}

	filterHeader := formatBrowseFilterSummary(st)
	var desc strings.Builder
	desc.WriteString(filterHeader + "\n\n")

	if len(jobs) == 0 {
		desc.WriteString("📭 **Không có tin nào khớp với bộ lọc hiện tại.**\nHãy thử đổi bộ lọc bên dưới hoặc chạy `/job scan` để thu thập tin mới!")
	} else {
		for idx, j := range jobs {
			num := st.Page*jobBrowsePageSize + idx + 1
			stackStr := "IT"
			if len(j.TechStack) > 0 {
				maxStack := len(j.TechStack)
				if maxStack > 4 {
					maxStack = 4
				}
				stackStr = strings.Join(j.TechStack[:maxStack], ", ")
			}
			loc := nonEmptyStr(j.Location, "Chưa rõ")
			if j.WorkMode != "" && !strings.Contains(strings.ToLower(loc), strings.ToLower(j.WorkMode)) {
				loc += " (" + j.WorkMode + ")"
			}
			extra := ""
			if j.Salary != "" {
				extra += " • 💰 " + truncateRunes(j.Salary, 22)
			}
			if j.Deadline != "" {
				extra += " • ⏰ " + truncateRunes(j.Deadline, 14)
			}
			desc.WriteString(fmt.Sprintf(
				"**%d.** %s **[%s] %s** — *%s* (`%d/10`)\n└ 💻 `%s` • 📍 %s%s • [🔗 Mở JD](%s)\n\n",
				num,
				services.ScoreBadge(j.Score),
				nonEmptyStr(j.Level, "IT"),
				truncateRunes(nonEmptyStr(j.Role, j.Title), 58),
				truncateRunes(nonEmptyStr(j.Company, "Xem link"), 32),
				j.Score,
				truncateRunes(stackStr, 42),
				truncateRunes(loc, 24),
				extra,
				j.URL,
			))
		}
	}

	embed := &discordgo.MessageEmbed{
		Title:       "💼 Bảng Tin Tuyển Dụng Intern / Fresher IT",
		Description: truncateRunes(desc.String(), 4000),
		Color:       0x3498DB,
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf("Trang %d/%d • Tổng %d tin phù hợp • Chọn tin ở menu dưới để Lưu / Đã Apply / Gợi ý CV", st.Page+1, totalPages, total),
		},
	}

	var rows []discordgo.MessageComponent

	// Row 1: Select a job on this page to view full card + personal action buttons
	if len(jobs) > 0 {
		pickOpts := make([]discordgo.SelectMenuOption, 0, len(jobs))
		for idx, j := range jobs {
			num := st.Page*jobBrowsePageSize + idx + 1
			label := truncateRunes(fmt.Sprintf("%d. [%s] %s", num, nonEmptyStr(j.Level, "IT"), nonEmptyStr(j.Role, j.Title)), 95)
			subDesc := truncateRunes(fmt.Sprintf("%s • %s • %d/10", nonEmptyStr(j.Company, "IT"), nonEmptyStr(j.Location, "VN"), j.Score), 95)
			pickOpts = append(pickOpts, discordgo.SelectMenuOption{
				Label:       label,
				Value:       j.ShortID,
				Description: subDesc,
			})
		}
		rows = append(rows, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					CustomID:    encodeBrowseCustomID("pick", st),
					Placeholder: "🔍 Chọn 1 tin để xem chi tiết, Lưu tin hoặc Gợi ý CV...",
					Options:     pickOpts,
				},
			},
		})
	}

	// Row 2: Tech Stack Filter
	stackChoices := []struct{ val, label string }{
		{"all", "💻 Tất cả Tech Stack"},
		{"go", "Go / Golang"},
		{"python", "Python (FastAPI / Django)"},
		{"java", "Java / Spring Boot"},
		{"node", "Node.js / TypeScript"},
		{"dotnet", ".NET / C#"},
		{"php", "PHP / Laravel"},
		{"frontend", "Frontend (React / Vue / Angular)"},
		{"mobile", "Mobile (Flutter / Android / iOS)"},
		{"data", "Data / AI / ML"},
		{"devops", "DevOps / Cloud"},
		{"qa", "QA / Tester"},
	}
	stackOpts := make([]discordgo.SelectMenuOption, 0, len(stackChoices))
	for _, ch := range stackChoices {
		stackOpts = append(stackOpts, discordgo.SelectMenuOption{
			Label:   ch.label,
			Value:   ch.val,
			Default: st.Stack == ch.val || (st.Stack == "" && ch.val == "all"),
		})
	}
	rows = append(rows, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.SelectMenu{
				CustomID:    encodeBrowseCustomID("stack", st),
				Placeholder: "💻 Lọc theo Tech Stack",
				Options:     stackOpts,
			},
		},
	})

	// Row 3: Level / Location / High-score Filter
	filterOpts := []discordgo.SelectMenuOption{
		{Label: "🔄 Đặt lại Cấp bậc & Khu vực (Tất cả)", Value: "reset"},
		{Label: "🎓 Cấp bậc: Chỉ Intern / Thực tập", Value: "lvl_intern", Default: st.Level == "intern"},
		{Label: "🚀 Cấp bậc: Chỉ Fresher / Entry", Value: "lvl_fresher", Default: st.Level == "fresher"},
		{Label: "🏙️ Khu vực: TP.HCM", Value: "loc_hcm", Default: st.Location == "hcm"},
		{Label: "🌴 Khu vực: Tây Ninh / Long An", Value: "loc_tayninh", Default: st.Location == "tayninh"},
		{Label: "🌐 Hình thức: Remote", Value: "loc_remote", Default: st.Location == "remote"},
		{Label: "🟢 Bật/Tắt chỉ hiện tin Điểm ≥ 8/10", Value: "score_8", Default: st.MinScore >= 8 && st.Level == "all" && st.Location == "all"},
	}
	rows = append(rows, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.SelectMenu{
				CustomID:    encodeBrowseCustomID("filter", st),
				Placeholder: "📍 Lọc Cấp bậc / Khu vực / Điểm AI...",
				Options:     filterOpts,
			},
		},
	})

	// Row 4: Pagination + Quick Personal Saved Jobs Button
	rows = append(rows, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				CustomID: encodeBrowseCustomID("prev", st),
				Label:    "◀ Trước",
				Style:    discordgo.SecondaryButton,
				Disabled: st.Page <= 0,
			},
			discordgo.Button{
				CustomID: encodeBrowseCustomID("refresh", st),
				Label:    fmt.Sprintf("🔄 Trang %d/%d", st.Page+1, totalPages),
				Style:    discordgo.SecondaryButton,
			},
			discordgo.Button{
				CustomID: encodeBrowseCustomID("next", st),
				Label:    "Sau ▶",
				Style:    discordgo.SecondaryButton,
				Disabled: st.Page+1 >= totalPages,
			},
			discordgo.Button{
				CustomID: interactions.BuildCustomID("job", "saved", "open", "all", "0"),
				Label:    "⭐ Đã lưu của tôi",
				Style:    discordgo.PrimaryButton,
			},
		},
	})

	return embed, rows, nil
}

func formatBrowseFilterSummary(st jobBrowseState) string {
	var tags []string
	if st.Stack != "" && st.Stack != "all" {
		tags = append(tags, fmt.Sprintf("Stack: `%s`", strings.ToUpper(st.Stack)))
	}
	if st.Level != "" && st.Level != "all" {
		tags = append(tags, fmt.Sprintf("Cấp: `%s`", strings.Title(st.Level)))
	}
	if st.Location != "" && st.Location != "all" {
		locLabel := map[string]string{
			"hcm":     "TP.HCM",
			"tayninh": "Tây Ninh / Long An",
			"hn":      "Hà Nội",
			"dn":      "Đà Nẵng",
			"remote":  "Remote",
		}[st.Location]
		if locLabel == "" {
			locLabel = st.Location
		}
		tags = append(tags, fmt.Sprintf("Khu vực: `%s`", locLabel))
	}
	if st.MinScore > 0 {
		tags = append(tags, fmt.Sprintf("Điểm: `≥ %d/10`", st.MinScore))
	}
	if st.Keyword != "" {
		tags = append(tags, fmt.Sprintf("Từ khóa: `%s`", st.Keyword))
	}
	if len(tags) == 0 {
		return "🔎 **Bộ lọc:** `Tất cả tin mới nhất`"
	}
	return "🔎 **Bộ lọc đang bật:** " + strings.Join(tags, " • ")
}

func buildDetailedCardComponents(rec storage.JobRecord) []discordgo.MessageComponent {
	rows := services.BuildJobCardComponents(rec.ShortID, rec.URL)
	rows = append(rows, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				CustomID: interactions.BuildCustomID("job", "act", "note", rec.ShortID),
				Label:    "📝 Ghi chú cá nhân",
				Style:    discordgo.SecondaryButton,
			},
			discordgo.Button{
				CustomID: interactions.BuildCustomID("job", "saved", "open", "all", "0"),
				Label:    "📂 Mở danh sách đã lưu",
				Style:    discordgo.SecondaryButton,
			},
		},
	})
	return rows
}

// ============================================================================
// 2. Job Card Actions (Save, Applied, Note Modal, AI CV Coach Modal, Report)
// ============================================================================

func (h *JobHandler) handleCardAction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if h.store == nil {
		h.respondJobEphemeral(s, i, "❌ Kho dữ liệu chưa sẵn sàng.")
		return
	}
	user := interactionUser(i)
	if user == nil {
		return
	}

	parts := interactions.ParseCustomID(i.MessageComponentData().CustomID)
	if len(parts) < 4 {
		return
	}
	act := parts[2]
	shortID := parts[3]

	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	defer cancel()

	rec, err := h.store.GetJobByShortID(ctx, shortID)
	if err != nil {
		h.respondJobEphemeral(s, i, "❌ Không tìm thấy tin tuyển dụng này.")
		return
	}

	switch act {
	case "save":
		if err := h.store.SetBookmarkState(ctx, user.ID, rec.URLHash, storage.BookmarkStateSaved); err != nil {
			h.respondJobEphemeral(s, i, "❌ Không thể lưu tin lúc này.")
			return
		}
		h.respondJobEphemeralWithComponents(
			s, i,
			fmt.Sprintf("⭐ Đã lưu **[%s] %s — %s** vào sổ tay của bạn! Xem lại bằng `/job saved`.", rec.Level, rec.Role, rec.Company),
			[]discordgo.MessageComponent{
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.Button{
							CustomID: interactions.BuildCustomID("job", "act", "note", rec.ShortID),
							Label:    "📝 Thêm ghi chú",
							Style:    discordgo.SecondaryButton,
						},
						discordgo.Button{
							CustomID: interactions.BuildCustomID("job", "saved", "open", "all", "0"),
							Label:    "📂 Xem tin đã lưu",
							Style:    discordgo.PrimaryButton,
						},
					},
				},
			},
		)

	case "apply":
		if err := h.store.SetBookmarkState(ctx, user.ID, rec.URLHash, storage.BookmarkStateApplied); err != nil {
			h.respondJobEphemeral(s, i, "❌ Không thể cập nhật trạng thái lúc này.")
			return
		}
		h.respondJobEphemeralWithComponents(
			s, i,
			fmt.Sprintf("📨 Đã đánh dấu **Đã Apply** cho **[%s] %s — %s**! Chúc bạn sớm nhận lịch phỏng vấn 🎉", rec.Level, rec.Role, rec.Company),
			[]discordgo.MessageComponent{
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.Button{
							CustomID: interactions.BuildCustomID("job", "act", "note", rec.ShortID),
							Label:    "📝 Ghi chú ngày nộp / lịch PV",
							Style:    discordgo.SecondaryButton,
						},
						discordgo.Button{
							CustomID: interactions.BuildCustomID("job", "saved", "open", storage.BookmarkStateApplied, "0"),
							Label:    "📨 Xem danh sách Đã Apply",
							Style:    discordgo.SuccessButton,
						},
					},
				},
			},
		)

	case "unsave":
		_ = h.store.DeleteBookmark(ctx, user.ID, rec.URLHash)
		h.respondJobEphemeral(s, i, fmt.Sprintf("🗑️ Đã bỏ lưu **[%s] %s — %s**.", rec.Level, rec.Role, rec.Company))

	case "note":
		existingNote := ""
		if bm, _ := h.store.GetBookmark(ctx, user.ID, rec.URLHash); bm != nil {
			existingNote = bm.Note
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseModal,
			Data: &discordgo.InteractionResponseData{
				CustomID: interactions.BuildCustomID("job", "modal", "note", rec.ShortID),
				Title:    truncateRunes("📝 Ghi chú: "+rec.Role, 45),
				Components: []discordgo.MessageComponent{
					discordgo.ActionsRow{
						Components: []discordgo.MessageComponent{
							discordgo.TextInput{
								CustomID:    "note_text",
								Label:       "Ghi chú cá nhân (ngày nộp CV, hẹn PV, lưu ý)",
								Style:       discordgo.TextInputParagraph,
								Placeholder: "VD: Đã gửi CV bản Backend Go ngày 31/12, HR hẹn phỏng vấn thứ 5...",
								Value:       truncateRunes(existingNote, 500),
								Required:    false,
								MaxLength:   500,
							},
						},
					},
				},
			},
		})

	case "ai":
		prefill := ""
		if sub, _ := h.store.GetSubscription(ctx, user.ID); sub != nil {
			prefill = sub.CVSummary
		}
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseModal,
			Data: &discordgo.InteractionResponseData{
				CustomID: interactions.BuildCustomID("job", "modal", "ai", rec.ShortID),
				Title:    truncateRunes("🤖 Gợi ý CV & PV: "+rec.Role, 45),
				Components: []discordgo.MessageComponent{
					discordgo.ActionsRow{
						Components: []discordgo.MessageComponent{
							discordgo.TextInput{
								CustomID:    "cv_summary",
								Label:       "Tóm tắt Kỹ năng & Project của bạn (tự lưu)",
								Style:       discordgo.TextInputParagraph,
								Placeholder: "VD: SV năm 4 CNTT, biết Go, Python, PostgreSQL, Docker; có project REST API & Bot Discord...",
								Value:       truncateRunes(prefill, 1200),
								Required:    true,
								MinLength:   10,
								MaxLength:   1500,
							},
						},
					},
				},
			},
		})

	case "report":
		isMod := isModeratorInteraction(i)
		cnt, hidden, err := h.store.ReportJob(ctx, user.ID, rec.URLHash, isMod)
		if err != nil {
			h.respondJobEphemeral(s, i, "❌ Không thể gửi báo cáo lúc này.")
			return
		}
		if hidden {
			h.respondJobEphemeral(s, i, "🚫 Đã ẩn tin tuyển dụng này khỏi danh sách toàn server (hết hạn / tin lỗi). Cảm ơn bạn đã đóng góp!")
		} else {
			h.respondJobEphemeral(s, i, fmt.Sprintf("🚩 Đã ẩn tin này khỏi danh sách của bạn và ghi nhận báo cáo (`%d/2`). Khi có thêm 1 người báo cáo nữa tin sẽ tự ẩn toàn server.", cnt))
		}
	}
}

func (h *JobHandler) handleNoteModalSubmit(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if h.store == nil {
		return
	}
	user := interactionUser(i)
	if user == nil {
		return
	}
	parts := interactions.ParseCustomID(i.ModalSubmitData().CustomID)
	if len(parts) < 4 {
		return
	}
	shortID := parts[3]
	note := extractModalText(i.ModalSubmitData(), "note_text")

	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	defer cancel()

	rec, err := h.store.GetJobByShortID(ctx, shortID)
	if err != nil {
		h.respondJobEphemeral(s, i, "❌ Không tìm thấy tin tuyển dụng này.")
		return
	}
	if err := h.store.SetBookmarkNote(ctx, user.ID, rec.URLHash, note); err != nil {
		h.respondJobEphemeral(s, i, "❌ Không thể lưu ghi chú.")
		return
	}
	h.respondJobEphemeral(s, i, fmt.Sprintf("📝 Đã cập nhật ghi chú cho **[%s] %s — %s**! Xem lại trong `/job saved`.", rec.Level, rec.Role, rec.Company))
}

func (h *JobHandler) handleAICVModalSubmit(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if h.store == nil || h.jobSvc == nil {
		return
	}
	user := interactionUser(i)
	if user == nil {
		return
	}
	parts := interactions.ParseCustomID(i.ModalSubmitData().CustomID)
	if len(parts) < 4 {
		return
	}
	shortID := parts[3]
	cvSummary := strings.TrimSpace(extractModalText(i.ModalSubmitData(), "cv_summary"))

	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	rec, err := h.store.GetJobByShortID(ctx, shortID)
	if cvSummary != "" {
		_ = h.store.UpdateCVSummary(ctx, user.ID, cvSummary)
	}
	cancel()

	if err != nil {
		h.respondJobEphemeral(s, i, "❌ Không tìm thấy tin tuyển dụng này.")
		return
	}

	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Flags: discordgo.MessageFlagsEphemeral,
		},
	}); err != nil {
		return
	}

	jobCopy := *rec
	go func() {
		advCtx, advCancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer advCancel()

		advice, usedAI, advErr := h.jobSvc.AdviseCV(advCtx, services.JobItemFromRecord(jobCopy), cvSummary)
		if advErr != nil {
			errMsg := fmt.Sprintf("❌ Phân tích CV thất bại: `%v`", advErr)
			_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &errMsg})
			return
		}

		modeText := "Rule Coach"
		if usedAI {
			modeText = "AI Mentor"
		}
		embed := &discordgo.MessageEmbed{
			Title:       truncateRunes(fmt.Sprintf("🤖 Tư Vấn Ứng Tuyển: [%s] %s", jobCopy.Level, jobCopy.Role), 250),
			URL:         jobCopy.URL,
			Description: truncateRunes(advice, 4000),
			Color:       0x9B59B6,
			Footer: &discordgo.MessageEmbedFooter{
				Text: fmt.Sprintf("%s • Công ty: %s • Tóm tắt CV của bạn đã được lưu cho lần sau", modeText, jobCopy.Company),
			},
		}
		embeds := []*discordgo.MessageEmbed{embed}
		_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Embeds: &embeds,
		})
	}()
}

// ============================================================================
// 3. Personal Job Tracker (/job saved)
// ============================================================================

func (h *JobHandler) executeSaved(
	s *discordgo.Session,
	i *discordgo.InteractionCreate,
	opts []*discordgo.ApplicationCommandInteractionDataOption,
) {
	if h.store == nil {
		h.respondJobEphemeral(s, i, "❌ Kho dữ liệu chưa sẵn sàng.")
		return
	}
	user := interactionUser(i)
	if user == nil {
		return
	}

	stateFilter := "all"
	for _, opt := range opts {
		if opt.Name == "status" {
			stateFilter = opt.StringValue()
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	defer cancel()

	embed, comps, err := h.buildSavedView(ctx, user.ID, stateFilter, 0)
	if err != nil {
		h.respondJobEphemeral(s, i, fmt.Sprintf("❌ Không tải được sổ tay việc làm: `%v`", err))
		return
	}
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: comps,
			Flags:      discordgo.MessageFlagsEphemeral,
		},
	})
}

func (h *JobHandler) handleSavedInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if h.store == nil {
		return
	}
	user := interactionUser(i)
	if user == nil {
		return
	}
	data := i.MessageComponentData()
	parts := interactions.ParseCustomID(data.CustomID)
	if len(parts) < 3 {
		return
	}
	act := parts[2]

	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	defer cancel()

	if act == "pick" {
		if len(data.Values) == 0 {
			return
		}
		rec, err := h.store.GetJobByShortID(ctx, data.Values[0])
		if err != nil {
			h.respondJobEphemeral(s, i, "❌ Không tìm thấy tin này.")
			return
		}
		bm, _ := h.store.GetBookmark(ctx, user.ID, rec.URLHash)
		embed := services.BuildJobEmbed(services.JobItemFromRecord(*rec))
		if bm != nil {
			stateLabel := "⭐ Đã lưu"
			if bm.State == storage.BookmarkStateApplied {
				stateLabel = "📨 Đã Apply"
			}
			noteVal := bm.Note
			if noteVal == "" {
				noteVal = "_(Chưa có ghi chú)_"
			}
			embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
				Name:   fmt.Sprintf("📌 Trạng thái của bạn: %s", stateLabel),
				Value:  truncateRunes(noteVal, 1000),
				Inline: false,
			})
		}

		comps := []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{
						CustomID: interactions.BuildCustomID("job", "act", "apply", rec.ShortID),
						Label:    "📨 Đánh dấu Đã Apply",
						Style:    discordgo.SuccessButton,
					},
					discordgo.Button{
						CustomID: interactions.BuildCustomID("job", "act", "note", rec.ShortID),
						Label:    "📝 Sửa ghi chú",
						Style:    discordgo.SecondaryButton,
					},
					discordgo.Button{
						CustomID: interactions.BuildCustomID("job", "act", "ai", rec.ShortID),
						Label:    "🤖 Gợi ý CV & PV",
						Style:    discordgo.PrimaryButton,
					},
					discordgo.Button{
						CustomID: interactions.BuildCustomID("job", "act", "unsave", rec.ShortID),
						Label:    "🗑️ Bỏ lưu",
						Style:    discordgo.DangerButton,
					},
				},
			},
		}
		if strings.HasPrefix(rec.URL, "http") {
			comps[0] = discordgo.ActionsRow{
				Components: append(comps[0].(discordgo.ActionsRow).Components, discordgo.Button{
					Label: "🔗 Mở JD",
					Style: discordgo.LinkButton,
					URL:   rec.URL,
				}),
			}
		}

		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Embeds:     []*discordgo.MessageEmbed{embed},
				Components: comps,
				Flags:      discordgo.MessageFlagsEphemeral,
			},
		})
		return
	}

	stateFilter := "all"
	page := 0
	if len(parts) > 3 && parts[3] != "" {
		stateFilter = parts[3]
	}
	if len(parts) > 4 {
		page, _ = strconv.Atoi(parts[4])
	}

	embed, comps, err := h.buildSavedView(ctx, user.ID, stateFilter, page)
	if err != nil {
		h.respondJobEphemeral(s, i, fmt.Sprintf("❌ Lỗi tải dữ liệu: `%v`", err))
		return
	}

	// "open" comes from public browse message -> send ephemeral; "tab"/"page" inside ephemeral -> update in place
	respType := discordgo.InteractionResponseUpdateMessage
	var flags discordgo.MessageFlags
	if act == "open" {
		respType = discordgo.InteractionResponseChannelMessageWithSource
		flags = discordgo.MessageFlagsEphemeral
	}
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: respType,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: comps,
			Flags:      flags,
		},
	})
}

func (h *JobHandler) buildSavedView(
	ctx context.Context,
	userID, stateFilter string,
	page int,
) (*discordgo.MessageEmbed, []discordgo.MessageComponent, error) {
	if page < 0 {
		page = 0
	}
	items, total, err := h.store.ListBookmarks(ctx, userID, stateFilter, jobSavedPageSize, page*jobSavedPageSize)
	if err != nil {
		return nil, nil, err
	}
	totalPages := 1
	if total > 0 {
		totalPages = (total + jobSavedPageSize - 1) / jobSavedPageSize
	}
	if page >= totalPages {
		page = totalPages - 1
		items, total, err = h.store.ListBookmarks(ctx, userID, stateFilter, jobSavedPageSize, page*jobSavedPageSize)
		if err != nil {
			return nil, nil, err
		}
	}

	var desc strings.Builder
	if len(items) == 0 {
		desc.WriteString("📭 **Chưa có tin tuyển dụng nào trong mục này.**\nHãy bấm nút `⭐ Lưu tin` hoặc `📨 Đã Apply` trên bất kỳ tin nào trong `/job list` hoặc kênh báo cáo hằng ngày!")
	} else {
		for idx, bm := range items {
			num := page*jobSavedPageSize + idx + 1
			badge := "⭐ Đã lưu"
			if bm.State == storage.BookmarkStateApplied {
				badge = "📨 Đã Apply"
			}
			desc.WriteString(fmt.Sprintf(
				"**%d.** `%s` **[%s] %s** — *%s* (`%d/10`) • [🔗 JD](%s)\n",
				num, badge, nonEmptyStr(bm.Job.Level, "IT"),
				truncateRunes(bm.Job.Role, 55), truncateRunes(bm.Job.Company, 30), bm.Job.Score, bm.Job.URL,
			))
			if bm.Note != "" {
				desc.WriteString(fmt.Sprintf("└ 📝 *%s*\n", truncateRunes(bm.Note, 90)))
			}
			desc.WriteString("\n")
		}
	}

	embed := &discordgo.MessageEmbed{
		Title:       "📂 Sổ Tay Ứng Tuyển Cá Nhân",
		Description: truncateRunes(desc.String(), 4000),
		Color:       0xF1C40F,
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf("Trang %d/%d • Tổng %d tin • Chỉ mình bạn nhìn thấy bảng này", page+1, totalPages, total),
		},
	}

	var rows []discordgo.MessageComponent
	if len(items) > 0 {
		opts := make([]discordgo.SelectMenuOption, 0, len(items))
		for idx, bm := range items {
			num := page*jobSavedPageSize + idx + 1
			opts = append(opts, discordgo.SelectMenuOption{
				Label:       truncateRunes(fmt.Sprintf("%d. [%s] %s", num, bm.Job.Level, bm.Job.Role), 95),
				Value:       bm.Job.ShortID,
				Description: truncateRunes(fmt.Sprintf("%s • %s", bm.State, bm.Job.Company), 95),
			})
		}
		rows = append(rows, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.SelectMenu{
					CustomID:    interactions.BuildCustomID("job", "saved", "pick"),
					Placeholder: "🔍 Chọn tin để đổi trạng thái, sửa ghi chú, Gợi ý CV hoặc bỏ lưu...",
					Options:     opts,
				},
			},
		})
	}

	rows = append(rows, discordgo.ActionsRow{
		Components: []discordgo.MessageComponent{
			discordgo.Button{
				CustomID: interactions.BuildCustomID("job", "saved", "tab", "all", "0"),
				Label:    "Tất cả",
				Style:     tabButtonStyle(stateFilter == "all" || stateFilter == ""),
			},
			discordgo.Button{
				CustomID: interactions.BuildCustomID("job", "saved", "tab", storage.BookmarkStateSaved, "0"),
				Label:    "⭐ Đã lưu",
				Style:    tabButtonStyle(stateFilter == storage.BookmarkStateSaved),
			},
			discordgo.Button{
				CustomID: interactions.BuildCustomID("job", "saved", "tab", storage.BookmarkStateApplied, "0"),
				Label:    "📨 Đã Apply",
				Style:    tabButtonStyle(stateFilter == storage.BookmarkStateApplied),
			},
			discordgo.Button{
				CustomID: interactions.BuildCustomID("job", "saved", "page", stateFilter, strconv.Itoa(maxInt(0, page-1))),
				Label:    "◀",
				Style:    discordgo.SecondaryButton,
				Disabled: page <= 0,
			},
			discordgo.Button{
				CustomID: interactions.BuildCustomID("job", "saved", "page", stateFilter, strconv.Itoa(page+1)),
				Label:    "▶",
				Style:    discordgo.SecondaryButton,
				Disabled: page+1 >= totalPages,
			},
		},
	})
	return embed, rows, nil
}

func tabButtonStyle(active bool) discordgo.ButtonStyle {
	if active {
		return discordgo.PrimaryButton
	}
	return discordgo.SecondaryButton
}

// ============================================================================
// 4. Personalized Job Alerts & CV Profile (/job subscribe)
// ============================================================================

func (h *JobHandler) executeSubscribe(
	s *discordgo.Session,
	i *discordgo.InteractionCreate,
	opts []*discordgo.ApplicationCommandInteractionDataOption,
) {
	if h.store == nil {
		h.respondJobEphemeral(s, i, "❌ Kho dữ liệu chưa sẵn sàng.")
		return
	}
	user := interactionUser(i)
	if user == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	defer cancel()

	existing, _ := h.store.GetSubscription(ctx, user.ID)
	sub := storage.JobSubscription{
		UserID:   user.ID,
		MinScore: 7,
		Active:   true,
	}
	if existing != nil {
		sub = *existing
	}

	if len(opts) > 0 {
		sub.Active = true
		for _, opt := range opts {
			switch opt.Name {
			case "stacks":
				sub.Stacks = opt.StringValue()
			case "levels":
				sub.Levels = opt.StringValue()
			case "locations":
				sub.Locations = opt.StringValue()
			case "min_score":
				sub.MinScore = int(opt.IntValue())
			case "dm":
				sub.NotifyDM = opt.BoolValue()
			}
		}
		if err := h.store.UpsertSubscription(ctx, sub); err != nil {
			h.respondJobEphemeral(s, i, fmt.Sprintf("❌ Lưu cài đặt thông báo thất bại: `%v`", err))
			return
		}
		if updated, _ := h.store.GetSubscription(ctx, user.ID); updated != nil {
			sub = *updated
		}
	} else if existing == nil {
		sub.Active = false
	}

	embed, comps := buildSubscriptionView(sub)
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: comps,
			Flags:      discordgo.MessageFlagsEphemeral,
		},
	})
}

func (h *JobHandler) handleSubscribeInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if h.store == nil {
		return
	}
	user := interactionUser(i)
	if user == nil {
		return
	}
	parts := interactions.ParseCustomID(i.MessageComponentData().CustomID)
	if len(parts) < 3 {
		return
	}
	act := parts[2]

	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	defer cancel()

	sub, _ := h.store.GetSubscription(ctx, user.ID)
	if sub == nil {
		sub = &storage.JobSubscription{
			UserID:   user.ID,
			MinScore: 7,
			Active:   false,
		}
	}

	switch act {
	case "cvmodal":
		_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseModal,
			Data: &discordgo.InteractionResponseData{
				CustomID: "job:modal:cvprofile",
				Title:    "📄 Hồ Sơ Kỹ Năng & CV Tóm Tắt",
				Components: []discordgo.MessageComponent{
					discordgo.ActionsRow{
						Components: []discordgo.MessageComponent{
							discordgo.TextInput{
								CustomID:    "cv_summary",
								Label:       "Kỹ năng, định hướng & project chính của bạn",
								Style:       discordgo.TextInputParagraph,
								Placeholder: "VD: Sinh viên năm 4 CNTT tại Hà Nội, tìm Intern/Fresher Backend (Go, Python, PostgreSQL, Docker)...",
								Value:       truncateRunes(sub.CVSummary, 1200),
								Required:    true,
								MinLength:   10,
								MaxLength:   1500,
							},
						},
					},
				},
			},
		})
		return

	case "toggle":
		newActive := !sub.Active
		_ = h.store.SetSubscriptionActive(ctx, user.ID, newActive)
		if updated, _ := h.store.GetSubscription(ctx, user.ID); updated != nil {
			sub = updated
		} else {
			sub.Active = newActive
		}

	case "toggledm":
		sub.NotifyDM = !sub.NotifyDM
		sub.Active = true
		_ = h.store.UpsertSubscription(ctx, *sub)
		if updated, _ := h.store.GetSubscription(ctx, user.ID); updated != nil {
			sub = updated
		}
	}

	embed, comps := buildSubscriptionView(*sub)
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: comps,
		},
	})
}

func (h *JobHandler) handleProfileModalSubmit(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if h.store == nil {
		return
	}
	user := interactionUser(i)
	if user == nil {
		return
	}
	cvSummary := strings.TrimSpace(extractModalText(i.ModalSubmitData(), "cv_summary"))

	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	defer cancel()

	if err := h.store.UpdateCVSummary(ctx, user.ID, cvSummary); err != nil {
		h.respondJobEphemeral(s, i, "❌ Không lưu được hồ sơ CV.")
		return
	}
	sub, _ := h.store.GetSubscription(ctx, user.ID)
	if sub == nil {
		sub = &storage.JobSubscription{UserID: user.ID, CVSummary: cvSummary, MinScore: 7}
	}
	embed, comps := buildSubscriptionView(*sub)
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content:    "✅ **Đã lưu hồ sơ kỹ năng/CV!** Khi bấm `🤖 Gợi ý CV & PV` trên bất kỳ tin nào, hệ thống sẽ tự điền sẵn hồ sơ này cho bạn.",
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: comps,
			Flags:      discordgo.MessageFlagsEphemeral,
		},
	})
}

func buildSubscriptionView(sub storage.JobSubscription) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	statusStr := "🔕 Đang tắt"
	color := 0x95A5A6
	if sub.Active {
		statusStr = "🔔 Đang bật"
		color = 0x2ECC71
	}
	delivery := "Tag gọn trong Thread báo cáo hằng ngày"
	if sub.NotifyDM {
		delivery = "📬 Gửi tin nhắn riêng (DM)"
	}
	cvText := "_(Chưa cập nhật — bấm nút bên dưới để lưu tóm tắt CV cho tính năng AI Gợi ý CV)_"
	if strings.TrimSpace(sub.CVSummary) != "" {
		cvText = truncateRunes(sub.CVSummary, 500)
	}

	embed := &discordgo.MessageEmbed{
		Title:       "🔔 Hồ Sơ & Đăng Ký Thông Báo Việc Làm Cá Nhân",
		Description: "Dùng `/job subscribe stacks:... levels:... locations:... min_score:...` để tinh chỉnh tiêu chí lọc thông báo tự động mỗi ngày.",
		Color:       color,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Trạng thái", Value: statusStr, Inline: true},
			{Name: "Điểm tối thiểu", Value: fmt.Sprintf("`≥ %d/10`", maxInt(5, sub.MinScore)), Inline: true},
			{Name: "Kênh nhận", Value: delivery, Inline: true},
			{Name: "Tech Stacks", Value: fmt.Sprintf("`%s`", nonEmptyStr(sub.Stacks, "Tất cả")), Inline: true},
			{Name: "Cấp bậc", Value: fmt.Sprintf("`%s`", nonEmptyStr(sub.Levels, "Tất cả")), Inline: true},
			{Name: "Khu vực", Value: fmt.Sprintf("`%s`", nonEmptyStr(sub.Locations, "Tất cả")), Inline: true},
			{Name: "📄 Tóm tắt Kỹ năng / CV đã lưu", Value: cvText, Inline: false},
		},
	}

	toggleLabel := "🔔 Bật thông báo"
	toggleStyle := discordgo.SuccessButton
	if sub.Active {
		toggleLabel = "🔕 Tắt thông báo"
		toggleStyle = discordgo.DangerButton
	}

	comps := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					CustomID: "job:sub:cvmodal",
					Label:    "📄 Cập nhật CV / Kỹ năng",
					Style:    discordgo.PrimaryButton,
				},
				discordgo.Button{
					CustomID: "job:sub:toggle",
					Label:    toggleLabel,
					Style:    toggleStyle,
				},
				discordgo.Button{
					CustomID: "job:sub:toggledm",
					Label:    "📬 Đổi Thread ↔ DM",
					Style:    discordgo.SecondaryButton,
				},
			},
		},
	}
	return embed, comps
}

// ============================================================================
// 5. Cooldown-Protected Scan & Instant SQLite Stats (/job scan, /job stats)
// ============================================================================

func (h *JobHandler) executeScan(
	s *discordgo.Session,
	i *discordgo.InteractionCreate,
	opts []*discordgo.ApplicationCommandInteractionDataOption,
) {
	var query string
	var dryRun bool
	for _, opt := range opts {
		switch opt.Name {
		case "query":
			query = strings.TrimSpace(opt.StringValue())
		case "dry_run":
			dryRun = opt.BoolValue()
		}
	}

	user := interactionUser(i)
	if user != nil && h.cooldowns != nil {
		cdDur := time.Duration(h.cfg.JobScanCooldownSeconds) * time.Second
		if isModeratorInteraction(i) && cdDur > 15*time.Second {
			cdDur = 15 * time.Second
		}
		if cdDur > 0 {
			if rem, ok := h.cooldowns.TryAcquire(user.ID, "job_scan", cdDur); !ok {
				h.respondJobEphemeral(s, i, fmt.Sprintf(
					"⏳ Bạn vừa chạy quét tin gần đây. Vui lòng đợi **%s** để tiết kiệm quota API (hoặc dùng `/job list` để lọc ngay các tin đã lưu)!",
					formatRemainingDuration(rem),
				))
				return
			}
		}
	}

	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
	}); err != nil {
		h.log.Error("failed to defer /job scan interaction", "error", err)
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()

		res, err := h.jobSvc.Scan(ctx, query, dryRun)
		if err != nil {
			msg := fmt.Sprintf("❌ Quét tin thất bại: `%v`", err)
			if errors.Is(err, services.ErrScanInProgress) {
				msg = "⏳ Bot đang chạy một lượt quét khác, vui lòng đợi lượt đó xong nhé!"
			}
			_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &msg})
			return
		}

		modeLabel := "Thực tế"
		if dryRun {
			modeLabel = "Dry-run (không lưu DB)"
		}
		queryLabel := ""
		if query != "" {
			queryLabel = fmt.Sprintf(" | Từ khóa: `%s`", query)
		}
		aiErrNote := ""
		if res.Stats.AIErrors > 0 {
			aiErrNote = fmt.Sprintf(" | Tạm hoãn do lỗi AI: **%d**", res.Stats.AIErrors)
		}
		summaryMsg := fmt.Sprintf(
			"✅ **Hoàn tất quét tin (%s)**%s | RSS: `%d` | Search: `%s` | AI: `%s`\n• Thu thập: **%d** | Trùng/Chéo: **%d** | Lọc loại: **%d** | AI loại: **%d**%s | **Tin mới: %d**",
			modeLabel,
			queryLabel,
			res.RSSCount,
			res.SearchProvider,
			res.AIProvider,
			res.Stats.Collected,
			res.Stats.AlreadySeen,
			res.Stats.FilteredOut,
			res.Stats.RejectedAI,
			aiErrNote,
			len(res.Jobs),
		)

		_, _ = s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
			Content: &summaryMsg,
		})

		const batchSize = 5
		for start := 0; start < len(res.Jobs); start += batchSize {
			end := start + batchSize
			if end > len(res.Jobs) {
				end = len(res.Jobs)
			}
			chunk := res.Jobs[start:end]
			embeds := make([]*discordgo.MessageEmbed, 0, len(chunk))
			var comps []discordgo.MessageComponent

			if len(chunk) == 1 && !dryRun {
				embeds = append(embeds, services.BuildJobEmbed(chunk[0]))
				comps = services.BuildJobCardComponents(chunk[0].ShortID, chunk[0].URL)
			} else {
				pickOpts := make([]discordgo.SelectMenuOption, 0, len(chunk))
				for idx, job := range chunk {
					embeds = append(embeds, services.BuildJobEmbed(job))
					if !dryRun && job.ShortID != "" {
						pickOpts = append(pickOpts, discordgo.SelectMenuOption{
							Label:       truncateRunes(fmt.Sprintf("%d. [%s] %s", start+idx+1, nonEmptyStr(job.Level, "IT"), nonEmptyStr(job.Role, job.Title)), 95),
							Value:       job.ShortID,
							Description: truncateRunes(fmt.Sprintf("%s • %s • %d/10", nonEmptyStr(job.Company, "IT"), nonEmptyStr(job.Location, "VN"), job.Score), 95),
						})
					}
				}
				if len(pickOpts) > 0 {
					comps = []discordgo.MessageComponent{
						discordgo.ActionsRow{
							Components: []discordgo.MessageComponent{
								discordgo.SelectMenu{
									CustomID:    encodeBrowseCustomID("pick", defaultBrowseState()),
									Placeholder: "🔍 Chọn 1 tin vừa quét để Lưu, Đã Apply hoặc Gợi ý CV...",
									Options:     pickOpts,
								},
							},
						},
					}
				}
			}

			if _, err := s.FollowupMessageCreate(i.Interaction, false, &discordgo.WebhookParams{
				Embeds:     embeds,
				Components: comps,
			}); err != nil {
				h.log.Error("failed to send /job scan followup embeds", "error", err)
			}
		}
	}()
}

func (h *JobHandler) executeStats(s *discordgo.Session, i *discordgo.InteractionCreate) {
	ctx, cancel := context.WithTimeout(context.Background(), jobDBTimeout)
	defer cancel()

	stats, err := h.jobSvc.Stats(ctx)
	if err != nil {
		h.respondJobEphemeral(s, i, fmt.Sprintf("❌ Không lấy được thống kê: `%v`", err))
		return
	}

	scheduleText := "Chưa cấu hình"
	if h.cfg != nil && h.cfg.JobChannelID != "" && len(h.cfg.JobDailyTimes) > 0 {
		nextRun, nextErr := services.NextScheduledRun(time.Now(), h.cfg.JobDailyTimes)
		nextStr := "N/A"
		if nextErr == nil {
			nextStr = nextRun.Format("02/01 15:04")
		}
		scheduleText = fmt.Sprintf(
			"Kênh <#%s> (tự gom Thread) | Giờ: `%s` | Lần tới: `%s`",
			h.cfg.JobChannelID,
			strings.Join(h.cfg.JobDailyTimes, ", "),
			nextStr,
		)
	}

	embed := &discordgo.MessageEmbed{
		Title: "📊 Thống Kê Hệ Thống Tìm Việc IT",
		Color: 0x3498DB,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "✅ Tin hợp lệ đang mở", Value: fmt.Sprintf("**%d**", stats["notified"]), Inline: true},
			{Name: "🔁 Trùng chéo đa sàn", Value: fmt.Sprintf("**%d**", stats["duplicate_cross_post"]), Inline: true},
			{Name: "🚫 Đã báo hết hạn/lỗi", Value: fmt.Sprintf("**%d**", stats["reported_expired"]), Inline: true},
			{Name: "🧹 Lọc từ khóa / Hết hạn", Value: fmt.Sprintf("**%d**", stats["filtered_out"]), Inline: true},
			{Name: "🤖 AI đánh giá loại", Value: fmt.Sprintf("**%d**", stats["rejected_ai"]), Inline: true},
			{Name: "📦 Tổng URL đã xử lý", Value: fmt.Sprintf("**%d**", stats["total"]), Inline: true},
			{Name: "⭐ Lượt Lưu / Đã Apply", Value: fmt.Sprintf("**%d**", stats["bookmarks"]), Inline: true},
			{Name: "🔔 Người đăng ký nhận tin", Value: fmt.Sprintf("**%d**", stats["subscribers"]), Inline: true},
			{Name: "⏰ Lịch báo cáo tự động", Value: scheduleText, Inline: false},
		},
	}

	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{embed},
		},
	})
}

// ============================================================================
// Helpers
// ============================================================================

func (h *JobHandler) respondJobEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, msg string) {
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: msg,
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	})
}

func (h *JobHandler) respondJobEphemeralWithComponents(
	s *discordgo.Session,
	i *discordgo.InteractionCreate,
	msg string,
	comps []discordgo.MessageComponent,
) {
	_ = s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content:    msg,
			Components: comps,
			Flags:      discordgo.MessageFlagsEphemeral,
		},
	})
}

func isModeratorInteraction(i *discordgo.InteractionCreate) bool {
	if i == nil || i.Member == nil {
		return false
	}
	const modPerms = discordgo.PermissionAdministrator |
		discordgo.PermissionManageServer |
		discordgo.PermissionManageMessages
	return (i.Member.Permissions & modPerms) != 0
}

func extractModalText(data discordgo.ModalSubmitInteractionData, inputID string) string {
	for _, comp := range data.Components {
		switch row := comp.(type) {
		case *discordgo.ActionsRow:
			for _, inner := range row.Components {
				if ti, ok := inner.(*discordgo.TextInput); ok && ti.CustomID == inputID {
					return ti.Value
				}
			}
		case discordgo.ActionsRow:
			for _, inner := range row.Components {
				switch ti := inner.(type) {
				case *discordgo.TextInput:
					if ti.CustomID == inputID {
						return ti.Value
					}
				case discordgo.TextInput:
					if ti.CustomID == inputID {
						return ti.Value
					}
				}
			}
		}
	}
	return ""
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
}

func nonEmptyStr(s, fallback string) string {
	if strings.TrimSpace(s) != "" {
		return s
	}
	return fallback
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
