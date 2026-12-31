# Security

CleanAll deletes files, so a mistake in what it deletes is treated as a security problem.

## Report privately

Use **Security > Report a vulnerability** in this repository for:

- a way to make CleanAll delete something outside its built-in rules;
- a way for another program or user to redirect a deletion, for example with links or by swapping folders;
- a way to run code or gain rights through CleanAll or its schedule.

Please include the version, the operating system and the steps. Use a sandbox profile (`scripts/sandbox.ps1` or `scripts/sandbox-mac.sh`), not your real files.

If CleanAll deleted something it shouldn't have and there is nothing sensitive in the report, a normal issue is fine.

## Supported versions

Only the latest release gets fixes.

## How deletion is limited

- Rules are compiled in. None are downloaded or read from settings.
- `internal/guard` checks each path against protected locations, your always-keep list and the enabled drives. It runs during the scan and again just before deletion.
- Links and mount points inside an item are never followed. A parent folder may be a link, as when you moved a profile folder to another drive; its real location is then checked against the same rules, again right before deletion.
- Each folder is checked for use, recorded, renamed and only then deleted, so an interrupted run can be finished safely. A single file is checked for use and deleted directly.
- When CleanAll can't tell whether something is in use, it leaves it.

## Known limits

- Programs running inside WSL, a virtual machine or a container aren't visible to CleanAll.
- Releases aren't code-signed or notarized yet. Verify the checksum and the build attestation.
- On macOS, a file that a program has mapped into memory after closing it may not be reported as in use.
