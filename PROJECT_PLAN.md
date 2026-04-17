# Wellbeing Daemon Project Plan

## Goal
Build a minimal background daemon for Hyprland that tracks foreground application time using the Hyprland event socket. Store data in append-only daily JSONL files (no database, no summary files). The Qt frontend will aggregate and cache later.

## Requirements
- Hyprland (Wayland) running.
- Event-driven tracking (no polling).
- Stable storage layout: monthly folders with daily JSONL logs.
- App key = `initialTitle` from Hyprland active window events.
- Minimal resource usage.

## Storage Layout
- Base directory: `~/.local/share/wellbeing/`
- Monthly folder: `YYYY-MM/`
- Daily log: `YYYY-MM-DD.log.jsonl`

### JSONL Line Format
```json
{"start":1711110000,"end":1711110037,"app_key":"<initialTitle>"}
```

Notes:
- `start` and `end` are Unix seconds (integer).
- Duration for the app is `end - start`.
- One line is written per focus change.

## High-Level Architecture
1) **Event listener** connects to Hyprland event socket:
   - Socket path: `$XDG_RUNTIME_DIR/hypr/<HYPRLAND_INSTANCE_SIGNATURE>/.socket2.sock`
2) **State machine** keeps:
   - `last_app_key`
   - `last_change_ts`
3) On each `activewindow` event:
   - Compute `now - last_change_ts` for the previous app.
   - Append a JSONL line for the previous app.
   - Update `last_app_key` and `last_change_ts` to the new focused window.
4) **Rotation**:
   - On day change, close old file and open new daily file.
   - On month change, create new monthly folder.

## Error Handling
- If the socket disconnects, retry with backoff.
- If `initialTitle` is missing, skip the event.
- If file write fails, log to stderr and continue (do not crash).

## Resource Usage
- CPU: near idle (event-driven, no polling).
- Disk writes: only on focus change.
- RAM: a few MB.

## Implementation Phases
1) **Bootstrap**
   - Create project folder structure.
   - Implement socket connection and event loop.
2) **Parsing**
   - Parse `activewindow` event payload.
   - Extract `initialTitle` as `app_key`.
3) **Recording**
   - Track timestamps and write JSONL lines.
   - Implement daily/monthly rotation.
4) **Resilience**
   - Reconnect on socket errors.
   - Handle edge cases (no active window, empty title).
5) **User service** (optional)
   - Add a user systemd unit to run on login.

## Test Plan (Manual)
1) Start daemon and switch focus between apps.
2) Confirm JSONL file lines appear for each focus change.
3) Verify entries include correct `start`, `end`, and `app_key`.
4) Force a day change (or mock the date) to test rotation.

## Open Decisions
- Language choice: Go (recommended) or Rust.
- Whether to include `class` in JSONL for future stability (optional).

## Next Steps
- Pick language.
- Implement minimal event listener and JSONL writer.
- Add simple CLI flags (data directory, log level).
