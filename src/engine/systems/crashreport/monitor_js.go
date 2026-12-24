package crashreport

import "errors"

// Browser games have no child process or native crash dialog. Keep the
// generated configuration and runtime hooks available without the reporter.
func Start(Config, string) error { return nil }
func Breadcrumb(string)          {}
func GPU(string)                 {}
func LoggingEnabled() bool       { return false }
func Failure(string)             {}

func Preview(Config, string) error {
	return errors.New("crash report preview requires a desktop session")
}
