// Cross-platform contract for the "quiet in full-screen" feature.
//
// The mini floating window is always-on-top, so while the user is watching a
// video in full screen or playing a full-screen game it would otherwise cover
// the content. FullscreenActive is the single probe the app layer (app_quiet.go:
// quietNow / quietWatch) polls to decide whether the float window must stay
// quiet. It is implemented per OS in fullscreen_windows.go and
// fullscreen_linux.go, both of which carry a //go:build tag.
//
// # FullscreenActive
//
// FullscreenActive reports whether the user is currently in a full-screen or
// do-not-disturb state: a state in which popups, and in particular the
// always-on-top mini window, should stay quiet instead of covering video or a
// full-screen game.
//
// It is safe to call from any goroutine and never blocks on user interaction;
// it does not change focus, does not show or hide any window, and has no side
// effects. The app layer polls it every 1.5s, so it must stay cheap.
//
// Platform behaviour:
//
//   - Windows (fullscreen_windows.go): calls shell32's
//     SHQueryUserNotificationState. QUNS_RUNNING_D3D_FULL_SCREEN (3),
//     QUNS_PRESENTATION_MODE (4) and QUNS_QUIET_TIME (6) always count as
//     "full-screen or do-not-disturb". QUNS_BUSY (2) is weaker — Windows also
//     returns it for full-screen overlays that merely sit in the background —
//     so it counts only when the foreground window (GetForegroundWindow)
//     itself covers its monitor (GetWindowRect equals rcMonitor from
//     GetMonitorInfo), has no WS_CAPTION, and belongs to another process
//     (GetWindowThreadProcessId pid != GetCurrentProcessId). If the API is
//     missing or returns a failure HRESULT, the same foreground-window check
//     is used as the fallback.
//   - Linux (fullscreen_linux.go): always false. There is no reliable
//     cross-desktop-environment full-screen detection API, so no judgement is
//     attempted.
//
// Errors are never surfaced: an inconclusive probe reports false, which lets
// the float window behave exactly as it did before this feature existed.
package browser
