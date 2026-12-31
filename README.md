# CleanAll

[Tiếng Việt](README.vi.md)

CleanAll finds files your computer can rebuild on its own, such as caches, old temporary files and old build output, on every local drive. It shows you what each one is, and deletes only what you pick. It runs on Windows 10/11 and macOS 12 or later.

![CleanAll listing safe items and items to review on three drives](docs/images/clean-en.png)

- **Every local drive.** Switch any drive off in Settings. Network and cloud drives are never scanned.
- **Daily, weekly and monthly groups**, so things that slow apps down when cleared too often are cleared less often.
- **Optional schedule** using Task Scheduler or launchd. CleanAll keeps nothing running in the background.
- **Deep scan** of whole drives for build output, installers, old releases, identical files, extracted archives and large files left untouched. You pick each item.
- **A log of every deleted file**, with its path and size.
- **Disk usage page** that shows which folders and files are largest. It only measures.
- **No internet connection.** No telemetry, ads or account. See [PRIVACY.md](PRIVACY.md).

Found a problem, or something CleanAll should or shouldn't clean? [Open an issue](../../issues).

## Before you clean

The Clean up page deletes permanently. It does not use the Recycle Bin or Trash, because files there still take up space. Deep scan is different: [see below](#deep-scan).

Items are marked either safe or "Review before deleting". Safe items are rebuilt or downloaded again when needed. Review items are never selected for you and never cleaned by the schedule:

| Review item | What you lose |
|---|---|
| Recycle Bin / Trash items over 30 days old | The files themselves |
| Temp folder that you moved outside your user profile (Windows) | Anything you saved there yourself |
| Old app versions | Going back to an older version without downloading it again |
| Old Rust build output, `node_modules` untouched for 30 days | Time to build or install again, and any edits made inside `node_modules` |
| Blue screen memory dumps (Windows, needs administrator rights) | Data for diagnosing that crash |
| Old Xcode device support files | Symbols for system versions your device no longer runs |

CleanAll looks for old `node_modules` folders and Rust build output on every drive, including projects kept in Documents, Desktop or Downloads, but not inside cloud-synced folders such as OneDrive or Dropbox. Those are review items. Apart from them, the Clean up page and the schedule never touch documents, photos, downloads, passwords, cookies, browsing history or chat messages, nor the Windows registry, WinSxS, Prefetch or Apple's own caches. An app's cache is skipped while that app is open.

## Deep scan

Deep scan looks beyond the known cache locations. It never selects anything for you and never runs on a schedule. Each result says why it is listed:

| Group | How CleanAll recognises it | When you clean |
|---|---|---|
| Build output and libraries | The folder name and the project's own files next to it, for Rust, JavaScript, web frameworks, .NET, Gradle, Python, CMake, Unity, Unreal, iOS, Flutter, Electron and PyInstaller | Deleted permanently |
| Docker and phone simulators | Containers, images, volumes, build cache, iOS simulators and runtimes, Android virtual devices and system images, not used for 10 days. Also `CoreSimulator.log` from 10 MB, whatever its age | Deleted permanently |
| Installers | `.msi`, `.msix`, `.appx`, `.iso`, `.dmg`, `.pkg`, `.xip`, or an `.exe` made by a known installer tool, 5 MB or larger | Recycle Bin or Trash |
| Old releases | Same folder and name, lower version number | Recycle Bin or Trash |
| Identical files | Same size and SHA-256, compared byte by byte again just before cleaning. One copy always stays | Recycle Bin or Trash |
| Extracted archives | Every file in the `.zip` is already next to it with the same size | Recycle Bin or Trash |
| Backups | Files and folders whose name says so (`backup`, `.bak`, `.old`, `name.bak-20260101`), extensions of backup software, anything directly inside a backup folder, and iPhone or iPad backups. 5 MB or larger, whatever the age, hidden folders included. Newer copies next to older ones are pointed out | Recycle Bin or Trash |
| Large files | 500 MB or more, unchanged for 180 days | Recycle Bin or Trash |
| Logs, crash dumps, unfinished downloads | Untouched for 7 days | Recycle Bin or Trash |

You can choose to delete files permanently instead. If a file doesn't fit in the Recycle Bin, CleanAll leaves it where it is and tells you.

For Docker, CleanAll asks the Docker running on this computer. It never starts Docker, never connects to a Docker on another computer, and never forces a deletion. For iOS simulators it asks Xcode's `simctl`. Just before deleting, it checks each item again and keeps any that was used in the meantime. Picking an image or volume that a stopped container still needs also picks that container.

A backup may be the only copy of your data, so CleanAll never suggests one. When you pick a whole backup folder, anything listed separately inside it is no longer picked, and the reverse. A folder that changed since the scan, or that has an open file, is kept. Backups that Windows or Time Machine manage are not listed.

Apart from those, Deep scan does not look inside system folders, Program Files, AppData or Library, installed programs and games, cloud-synced folders, or the stores of developer tools such as `.cargo` and `.vscode`. Files that exist only in the cloud are never downloaded. Inside a project, identical files and archives are not listed, because the project may need every copy.

## Install

Download the Windows `.exe` or the macOS `.dmg`, plus `SHA256SUMS.txt`, from the [latest release](../../releases/latest). Compute the checksum and compare it with the line for that file in `SHA256SUMS.txt` (upper or lower case doesn't matter):

```
Get-FileHash CleanAll-*-windows-x64.exe  # Windows PowerShell
shasum -a 256 -c SHA256SUMS.txt --ignore-missing   # macOS Terminal, in the download folder
```

**Windows.** Run the file; there is nothing to install. Keep it in a permanent folder if you use the schedule. The file isn't code-signed yet, so SmartScreen may warn you: choose **More info**, then **Run anyway**, only if the checksum matches. Windows 10 may need the [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/).

**macOS.** The app isn't notarized yet, so macOS blocks it the first time. Continue only if the checksum matches:

1. Open the `.dmg` and drag CleanAll to Applications.
2. Open CleanAll once and close the warning.
3. Go to **System Settings > Privacy & Security**, scroll down and choose **Open Anyway**. On macOS 12 it is **System Preferences > Security & Privacy > General**.
4. Confirm, and CleanAll opens. macOS doesn't ask again.

To include the Trash, external drives and projects in Documents, Desktop and Downloads, turn on CleanAll under **Full Disk Access**. Without it, everything else still works.

To check that a file was built from this repository: run `gh attestation verify` on it with `--repo` set to this repository.

## Remove

Turn off every schedule in CleanAll first, then delete the app. Settings and logs are in `%LOCALAPPDATA%\CleanAll` on Windows and `~/Library/Application Support/CleanAll` on macOS; delete that folder too if you don't need them. On Windows, notifications also register the app under `HKCU\Software\Classes`, in entries that name CleanAll.

## Known limits

- On Windows, exFAT and FAT drives are scanned, but Windows can't confirm there that a file is unused, so CleanAll leaves those files.
- On macOS, the Trash of exFAT and FAT drives is skipped, because those drives don't record when a file was moved to it.
- On macOS, cache locations set in `.zshrc` aren't visible to apps opened from the Dock, so a cache you moved that way isn't found.
- On macOS, copies made in Finder on an APFS drive share their data until one changes, so removing an identical file may free less than shown.
- Programs running inside WSL, a virtual machine or a container aren't visible. If one of them uses a project's `node_modules`, add that project to the always-keep list.
- Deep scan doesn't list a `node_modules` folder without a lock file, a Yarn 1 workspace member, or a Python environment without a dependency list: nothing says how to install them again.
- Docker doesn't record image runs that used `--rm`, so an image you use that way every day can still be listed.
- Docker doesn't record when a volume was last used. For a volume with no container, for example after `docker compose down`, the date shown is when it was created.
- On Windows, Docker's virtual disk doesn't shrink by itself. Docker reuses the space you free, but the drive doesn't gain it right away.
- Docker must be running to be scanned. Docker installed inside a WSL distribution without Docker Desktop isn't seen.
- The always-keep list stores paths. If a removable drive gets a different letter, add its folder again.

## Command line

```
CleanAll --scan                         print scan results as JSON, delete nothing
CleanAll --deep                         print deep scan results as JSON, delete nothing
CleanAll --auto daily|weekly|monthly    run a schedule that is turned on
CleanAll --version
```

## Build

You need Go 1.26 and Node 24, plus `windres` (MinGW-w64) on Windows or the Xcode Command Line Tools on macOS.

```
.\build.ps1        # Windows: bin\CleanAll.exe
./build-mac.sh     # macOS:   bin/CleanAll.app, .zip and .dmg
```

To try it without risk, `scripts/sandbox.ps1` and `scripts/sandbox-mac.sh` create a fake user profile to clean. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE). The bundled Be Vietnam Pro font uses the SIL Open Font License; see [THIRD_PARTY.md](THIRD_PARTY.md).
