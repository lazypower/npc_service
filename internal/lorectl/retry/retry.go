package retry

import (
	"fmt"
	"log"
	"math"
	"time"

	"npc_service/internal/lorectl/config"
)

// RetryPhase retries a phase based on retry config.
func RetryPhase(cfg config.RetryConfig, phaseName string, fn func() error) error {
	if !cfg.Enabled {
		return fn()
	}

	maxAttempts := cfg.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 1
	}

	if cfg.BackoffMultiplier <= 0 {
		cfg.BackoffMultiplier = 1
	}

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}

		log.Printf("[retry] %s attempt %d/%d: %v", phaseName, attempt, maxAttempts, err)
		if attempt < maxAttempts {
			backoff := time.Duration(cfg.BackoffInitialMs) * time.Millisecond
			backoff = time.Duration(float64(backoff) * math.Pow(cfg.BackoffMultiplier, float64(attempt-1)))
			if backoff > 0 {
				time.Sleep(backoff)
			}
		}
	}

	return fmt.Errorf("%s failed after %d attempts", phaseName, maxAttempts)
}
