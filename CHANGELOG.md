# Changelog

## 1.3.0 - 2027-01-01

First public version.

### Added
- Deep scan lists backups: files and whole folders that look like backups, from 5 MB, whatever their age, hidden folders included, and iPhone and iPad backups. None is suggested, and older copies that have a newer one next to them can be selected in one click.

## 1.2.0

Private version.

### Added
- Deep scan also lists Docker containers, images, volumes and build cache, iOS simulators and runtimes, and Android virtual devices and system images that have not been used for 10 days, plus the ever-growing `CoreSimulator.log`.

### Fixed
- Sparse files, such as the disks of virtual devices, are counted by the space they really take up.

## 1.1.0

Private version.

### Added
- Deep scan page. It goes through every folder on every drive and lists build output of 11 kinds of projects, installers, old releases, identical files, extracted archives, large files left untouched, old logs and unfinished downloads. Nothing is selected for you, and files go to the Recycle Bin or Trash.
- Scans every local drive. Each drive can be turned off.
- macOS version (Apple silicon and Intel).
- English interface. The language follows the system and can be changed in Settings.
- Disk usage page showing the largest folders and files on a drive.
- Finds `node_modules` of JavaScript projects untouched for 30 days, and Steam shader caches, on any drive.
- Finds package caches that were moved to another drive with environment variables.

### Changed
- Safe items you clear stay cleared the next time you open the app, and the schedule skips them too. Review items must be selected again after each cleanup.
- Each drive shows what is safe and what needs review separately.
- "Only clean when free space is below" is now checked for each drive separately.
- Projects are found automatically, so the list of project folders is gone from Settings.

### Fixed
- Rust projects built with recent Cargo versions, which arrange the `target` folder differently, were missed.

### Fixed (macOS)
- Measuring a drive without Full Disk Access no longer makes macOS ask for access to the media library. Folders it can't read are now listed as unreadable.
- The menu bar follows the app language and no longer links to the Wails website.
- The window can be dragged by the top edge of the page.
- Release builds always use Go 1.26, because Go 1.27 needs macOS 13.
- MCP servers started with `npx` no longer stop the JavaScript package cache and old `node_modules` from being cleaned, and neither do Node.js commands that exit during the check.

## 1.0.0

Private Windows version: daily, weekly and monthly cleaning, schedule, history and logs.
