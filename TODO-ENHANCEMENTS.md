# TODO: Edit Command Improvements & Fixes

This file tracks remaining work for the `sn edit note` command on the `feature/improved-edit` branch. Interactive editor mode was deprioritized per user preference.

## Completed
- **Title-based lookup**: `processEditNote` now supports `--title` (exact match via `getNotesByTitle`) in addition to `--uuid`. Handles multiple matches with clear error. (Updated lookup logic, error messages, early-exit message.)
- **CLI updates**: Updated Bash completion to include new flags. Improved flag descriptions and marked editor/tag flags appropriately.
- **Non-interactive core**: `--new-title` (`-T`), `--new-text` (`-t`), `--append-text` (`-a`) now fully functional with title lookup.
- **Session reliability (Fedora 44+)**: File-based encrypted session fallback implemented (`~/.config/sn-cli/session.json` with AES encryption). `SN_SESSION_KEY` env var (or `--session-key`) now reliably used for `sn --use-session` commands (see README). Detects and avoids "invalid session found in keyring" error from GNOME keyring incompatibility. Updated `cmd/sncli/main.go`, `cmd/sncli/session.go`, docs. `sn session --add` followed by `SN_SESSION_KEY=... sn --use-session search --tag ...` works.

**Note**: New sessions have `AccessExpiration=0` (epoch), causing `session.Valid()` to return false and `GenCacheDBPath` to return "invalid session or appName". `sn session --status` shows empty user + 1970-01-01 dates. The library's `UpdateSession` (in the vendored copy) was patched per user choice ("1") to respect `SN_SESSION_KEY`. File fallback avoids keyring/GNOME errors and the "encryption key for updated session:" prompt. `sn session --remove && SN_SESSION_KEY=your-key sn session --add && SN_SESSION_KEY=your-key sn --use-session search --tag WhosWho` is the reliable workflow on Fedora 44+ (per constraints; full population in `gosn-v2` not addressed).
- **Documentation**: This file created to track enhancements. Updated README.md "Session Storage" section and help text.

## High Priority (Next)
1. **Tag support** (`--add-tag` / `-A`, `--remove-tag` / `-R`):
   - Integrate with `internal/sncli` helpers (`tagNotes`, `AddTagsInput`, `upsertTagReferences`, `tagNotesInput`).
   - Support adding/removing tags on the target note (requires fetching/updating tag references).
   - Update `processEditNote` to call tagging logic after content/title update (before or after sync).
   - Handle `--add-tag` + `--remove-tag` together if needed.

2. **Error handling & robustness**:
   - Improve UUID/title validation (trim whitespace, handle empty strings better).
   - Add support for fuzzy/regex title matching (consistent with `get`/`search`).
   - Better sync error recovery and conflict handling.

3. **Update documentation**:
   - Expand README.md examples for `sn edit note --title "Foo" --new-text "..." --add-tag bar`.
   - Update command help text and CHANGELOG.md with new capabilities.
   - Document limitations (no interactive editor yet, tags planned).

## Medium Priority
- **Restore interactive editor mode** (if needed later):
  - Wire `--editor` flag back into `processEditNote`.
  - Use `captureInputFromEditor` + `parseEditorOutput`.
  - Support both modes cleanly (flags vs editor).
- **Batch editing**: Support editing multiple notes (by tag, search query).
- **Tests**: Add unit tests for `processEditNote` (title lookup, append, non-interactive cases). Extend `note_test.go`.
- **Performance**: Avoid loading all notes for title lookup if possible (optimize `getNotesByTitle` or use DB index).

## Low Priority / Nice-to-Haves
- Support for updating other note metadata (pinned, trashed, editor preference, etc.).
- `--dry-run` flag to preview changes.
- Integration with `sn organize` or AI-powered edits.
- Full deprecation/cleanup of old `getNoteByUUID` if no longer used elsewhere.

## Usage Examples (Target)
```bash
# Update by title
sn edit note --title "Meeting Notes" --new-title "Q1 Planning" --append-text "Follow up with team"

# Replace content
sn edit note --uuid abc123 --new-text "Completely new content here"

# Add tags (planned)
sn edit note --title "Report" --add-tag finance --add-tag urgent
```

**Last Updated**: $(date +%Y-%m-%d)

See `claudedocs/priority1_improvements.md` and `cmd/sncli/note.go:173` for related context.
