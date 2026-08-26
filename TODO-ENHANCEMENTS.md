# TODO: Edit Command Improvements & Fixes

This file tracks remaining work for the `sn edit note` command on the `feature/improved-edit` branch. Interactive editor mode was deprioritized per user preference.

## Completed
- **Title-based lookup**: `processEditNote` supports `--title` (exact match via `getNotesByTitle`) in addition to `--uuid`.
- **Non-interactive core**: `--new-title` (`-T`), `--new-text` (`-t`), `--append-text` (`-a`).
- **Session file fallback**: `sn session --add` writes a usable session to `~/.config/sn-cli/session.json`. `--use-session` / `SN_USE_SESSION=true` loads that file, then the keyring. Search and edit sync with that session. Placeholder tokens are rejected.
- **Tag add for edit note**: `--add-tag` / `-A` creates tags and attaches Tag→Note references via `TagItemsConfig.FindUUIDs`.

## High Priority (Next)
1. **Error handling & robustness**:
   - Improve UUID/title validation (trim whitespace, handle empty strings better).
   - Add support for fuzzy/regex title matching (consistent with `get`/`search`).
   - Better sync error recovery and conflict handling.
   - Full `--remove-tag` support.
2. **Tests**: expand `note_test.go` for tag editing.

## Medium Priority
- Restore interactive editor mode (`--editor`) if needed later.
- Batch editing (by tag or search query).
- Unit tests for `processEditNote` (title lookup, append, non-interactive cases).
- Avoid loading all notes for title lookup if possible.

## Low Priority / Nice-to-Haves
- Update other note metadata (pinned, trashed, editor preference).
- `--dry-run` flag to preview changes.
- Integration with `sn organize` or AI-powered edits.

## Usage Examples
```bash
sn session --add
export SN_USE_SESSION=true

sn edit note --title "Meeting Notes" --new-title "Q1 Planning" --append-text "Follow up with team"
sn edit note --uuid abc123 --new-text "Completely new content here"
sn edit note --title "Report" --add-tag finance --add-tag urgent
sn search --tag finance
```

**Last Updated**: 2026-08-26
