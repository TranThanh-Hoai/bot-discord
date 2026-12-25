package interactions

import (
	"log/slog"
	"strings"

	"github.com/bwmarrin/discordgo"
)

const (
	// CustomIDSeparator is the standard delimiter used across RPG component/modal custom IDs.
	CustomIDSeparator = ":"
	// MaxCustomIDLength is Discord's maximum allowed length for component/modal custom_id.
	MaxCustomIDLength = 100
)

// HandlerFunc handles an incoming Discord interaction (component or modal submit).
type HandlerFunc func(s *discordgo.Session, i *discordgo.InteractionCreate)

type prefixEntry struct {
	prefix  string
	handler HandlerFunc
}

// Router dispatches Discord MessageComponent (buttons, select menus) and ModalSubmit
// interactions by exact custom_id or longest matching prefix.
type Router struct {
	componentExact    map[string]HandlerFunc
	componentPrefixes []prefixEntry
	modalExact        map[string]HandlerFunc
	modalPrefixes     []prefixEntry
	log               *slog.Logger
}

// NewRouter creates a new component & modal interaction router.
func NewRouter(log *slog.Logger) *Router {
	if log == nil {
		log = slog.Default()
	}
	return &Router{
		componentExact: make(map[string]HandlerFunc),
		modalExact:     make(map[string]HandlerFunc),
		log:            log,
	}
}

// HandleComponent registers a handler for an exact component custom_id.
func (r *Router) HandleComponent(customID string, h HandlerFunc) {
	r.componentExact[customID] = h
}

// HandleComponentPrefix registers a handler matching any component custom_id with the given prefix.
// When multiple prefixes match, the longest prefix wins.
func (r *Router) HandleComponentPrefix(prefix string, h HandlerFunc) {
	r.componentPrefixes = upsertPrefix(r.componentPrefixes, prefix, h)
}

// HandleModal registers a handler for an exact modal custom_id.
func (r *Router) HandleModal(customID string, h HandlerFunc) {
	r.modalExact[customID] = h
}

// HandleModalPrefix registers a handler matching any modal custom_id with the given prefix.
// When multiple prefixes match, the longest prefix wins.
func (r *Router) HandleModalPrefix(prefix string, h HandlerFunc) {
	r.modalPrefixes = upsertPrefix(r.modalPrefixes, prefix, h)
}

// DispatchComponent routes an InteractionMessageComponent to its matching handler.
// Returns true if a handler was found and executed.
func (r *Router) DispatchComponent(s *discordgo.Session, i *discordgo.InteractionCreate) bool {
	customID := i.MessageComponentData().CustomID
	h := r.match(customID, r.componentExact, r.componentPrefixes)
	if h == nil {
		r.log.Warn("unhandled component interaction", "custom_id", customID)
		return false
	}
	h(s, i)
	return true
}

// DispatchModal routes an InteractionModalSubmit to its matching handler.
// Returns true if a handler was found and executed.
func (r *Router) DispatchModal(s *discordgo.Session, i *discordgo.InteractionCreate) bool {
	customID := i.ModalSubmitData().CustomID
	h := r.match(customID, r.modalExact, r.modalPrefixes)
	if h == nil {
		r.log.Warn("unhandled modal interaction", "custom_id", customID)
		return false
	}
	h(s, i)
	return true
}

func (r *Router) match(customID string, exact map[string]HandlerFunc, prefixes []prefixEntry) HandlerFunc {
	if h, ok := exact[customID]; ok {
		return h
	}
	var best HandlerFunc
	bestLen := -1
	for _, entry := range prefixes {
		if strings.HasPrefix(customID, entry.prefix) && len(entry.prefix) > bestLen {
			best = entry.handler
			bestLen = len(entry.prefix)
		}
	}
	return best
}

func upsertPrefix(entries []prefixEntry, prefix string, h HandlerFunc) []prefixEntry {
	for idx := range entries {
		if entries[idx].prefix == prefix {
			entries[idx].handler = h
			return entries
		}
	}
	return append(entries, prefixEntry{prefix: prefix, handler: h})
}

// BuildCustomID joins parts with CustomIDSeparator (":").
func BuildCustomID(parts ...string) string {
	return strings.Join(parts, CustomIDSeparator)
}

// ParseCustomID splits a custom_id by CustomIDSeparator (":").
func ParseCustomID(customID string) []string {
	if customID == "" {
		return nil
	}
	return strings.Split(customID, CustomIDSeparator)
}
