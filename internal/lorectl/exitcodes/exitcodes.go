package exitcodes

// Exit codes for lorectl
// Spec reference: Section 16
const (
	ExitSuccess              = 0
	ExitUsageError           = 1
	ExitFilesystemError      = 2
	ExitChunkingFailure      = 3
	ExitPhase0Failure        = 4
	ExitPhase1Failure        = 5
	ExitPhase2Failure        = 6
	ExitMergeFailure         = 7
	ExitDeterminismViolation = 8
)
