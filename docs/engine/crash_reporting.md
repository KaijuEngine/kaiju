# Desktop crash reporting

Kaiju Editor offers to open a draft in [KaijuEngine/kaiju](https://github.com/KaijuEngine/kaiju/issues).
The active game's reporting settings apply only to that game.

## Configure a game

1. Open **Settings → Project → Crash reporting**. Reporting starts **Off**.
2. Choose **GitHub Issues** and enter `owner/repository`, or choose **HTTPS endpoint** and enter a URL such as `https://reports.example.org/crashes`. The URL is public in the shipped binary. Leave out credentials, query strings, fragments and tokens.
3. Set the public game version. Optionally include the GPU model and warning or error locations, offer a restart, or enable interactive debug reporting.
4. Use **Preview & test report** to review synthetic data. Sending the sample requires confirmation and goes to the configured destination. The preview disables restart.
5. Leave Settings to save and rebuild the game. Projects pinned to an older SDK must update to a runtime that includes the reporter.

The reporter runs in a separate process using the same executable. It needs no Vulkan context or game assets. On Windows the native dialog supports copying the full JSON and saving a copy to the user’s home directory. Linux uses Zenity or KDialog and opens drafts with xdg-open. macOS uses system dialogs. Missing dialog helpers prevent submission. Restart launches the executable without the original command-line flags.

## Consent and report contents

Closing or declining sends nothing. Opening a GitHub draft sends its title and body to GitHub in the URL, which can remain in browser history. Review the draft before publishing. Reports on public repositories are public. Long drafts keep the top stack frames and most recent activity within a 2,000-character encoded URL.

The monitor records up to 32 timestamped events in memory. The editor records workspace changes, action IDs, stage loads and saves, content imports, material saves and builds. Games record startup, renderer initialization, stage loading and shutdown. To record another event, import `kaijuengine.com/engine/systems/crashreport` and call `crashreport.Breadcrumb("Opening inventory")`. Use static public labels. Custom labels, extension IDs and optional comments can be shared verbatim. Never pass secrets, player input or project paths.

The report uses a recognized failure category and up to 24 Go source file names with line numbers. It omits arbitrary panic messages, stack arguments, absolute paths and raw logs. The optional warning and error setting adds severity and source locations to the event history. Review source file names and comments before submitting.

## HTTPS receiver

Accept a JSON POST with `Content-Type: application/json` and return a 2xx status within eight seconds. Redirects are rejected. A failed attempt can be retried manually. Deduplicate retries by `reportId` and group similar failures by `fingerprint`. Treat every field as untrusted, apply rate and size limits and escape values before display.

```json
{
  "schemaVersion": 1,
  "reportId": "example",
  "application": "My Game",
  "version": "1.0",
  "build": "b1a600c3f0247349",
  "platform": "windows/amd64",
  "gpu": "Example GPU",
  "uptimeSeconds": 92,
  "error": "index out of range",
  "fingerprint": "1234567812345678",
  "stackTrace": ["inventory.go:42"],
  "breadcrumbs": ["14:12:36 Loading stage", "14:13:00 Opening inventory"],
  "comment": "I opened my inventory."
}
```

Version, build, GPU, stack trace, breadcrumbs and comment can be absent. Event timestamps use UTC. Preview reports use the error value `Test crash report`.

## Coverage

Monitoring starts during desktop bootstrap before opening the content database. It handles unhandled Go panics from any goroutine, fatal errors that emit Go crash output, startup errors returned by bootstrap and render thread submission failures. It cannot guarantee reports for failures before bootstrap, hard native crashes, hangs, power loss or forced termination. It uses Go's single additional `debug.SetCrashOutput` destination. Replacing it in game code disables runtime crash capture.

Android, automated integration tests and AI driver runs skip the monitor. A regular exit does not generate a report.
