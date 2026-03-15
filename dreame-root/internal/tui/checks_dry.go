package tui

// DrySystemChecker skips all real system checks for dry-run and test modes.
type DrySystemChecker struct{}

func (DrySystemChecker) RequireRoot() error              { return nil }
func (DrySystemChecker) DetectVM() string                 { return "" }
func (DrySystemChecker) DetectEphemeralFS(string) string { return "" }
func (DrySystemChecker) CheckUSBControllers() error       { return nil }
