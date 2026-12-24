package engine

import (
	"time"

	"bot-discord/internal/storage"
)

// StaminaRegenInterval is the duration required to regenerate 1 Stamina point.
const StaminaRegenInterval = 5 * time.Minute

// RegenerateStamina applies passive stamina regeneration based on elapsed time since last update.
// Returns the amount of stamina recovered.
func RegenerateStamina(p *storage.Player, now time.Time) int {
	if p == nil {
		return 0
	}
	nowUTC := now.UTC()
	if p.StaminaUpdatedAt == nil {
		p.StaminaUpdatedAt = &nowUTC
		return 0
	}
	if p.Stamina >= p.MaxStamina {
		p.StaminaUpdatedAt = &nowUTC
		return 0
	}

	elapsed := nowUTC.Sub(p.StaminaUpdatedAt.UTC())
	if elapsed < StaminaRegenInterval {
		return 0
	}

	regen := int(elapsed / StaminaRegenInterval)
	if regen <= 0 {
		return 0
	}

	before := p.Stamina
	p.Stamina = min(p.MaxStamina, p.Stamina+regen)
	if p.Stamina >= p.MaxStamina {
		p.StaminaUpdatedAt = &nowUTC
	} else {
		advanced := p.StaminaUpdatedAt.UTC().Add(time.Duration(regen) * StaminaRegenInterval)
		p.StaminaUpdatedAt = &advanced
	}
	return p.Stamina - before
}

// NextStaminaIn returns the duration until the next +1 Stamina regeneration tick (0 if full).
func NextStaminaIn(p *storage.Player, now time.Time) time.Duration {
	if p == nil || p.Stamina >= p.MaxStamina || p.StaminaUpdatedAt == nil {
		return 0
	}
	elapsed := now.UTC().Sub(p.StaminaUpdatedAt.UTC())
	rem := StaminaRegenInterval - (elapsed % StaminaRegenInterval)
	if rem < 0 {
		return 0
	}
	return rem
}
