# Privacy

[Tiếng Việt](PRIVACY.vi.md)

CleanAll does not collect, send or sell any data. The app makes no network connections: it has no telemetry, crash reporting, update check or account.

**What it reads.** File names, sizes and dates on the drives you leave on, a few project files that identify a build folder (such as `package.json`), the contents of files that Deep scan compares or checks (possible duplicates, installers and `.zip` files), the device name written in the `Info.plist` of iPhone and iPad backups, and the list of running programs, so that it can skip apps that are open. For tools such as Node.js and Python it also reads the command line and working folder, to tell which project is running. It also asks two developer tools on this computer, if you have them, what they are holding: Docker, through its local socket, and Xcode's `simctl`. It never connects to a Docker on another computer. None of that is stored.

**What it stores, on your computer only.** Your settings, a history of cleanups, and a log listing the path and size of each deleted file or file moved to the Recycle Bin or Trash, and the name of each deleted Docker or simulator item. These are in `%LOCALAPPDATA%\CleanAll` on Windows and `~/Library/Application Support/CleanAll` on macOS. Delete that folder to remove them. Turn off every schedule first; [Remove](README.md#remove) lists what else the system keeps. Log files contain file names, so look through them before attaching one to a bug report.

**What it opens.** The link to the download page in Settings opens in your browser, and only when you click it. Builds you make yourself don't show this link unless you set an address. That site's own privacy policy then applies.

On Windows the interface is drawn by Microsoft Edge WebView2, and on macOS by WebKit. Both are part of the system and follow Microsoft's and Apple's policies. CleanAll loads only its own built-in files in them.
