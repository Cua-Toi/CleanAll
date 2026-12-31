export type Cadence = 'daily' | 'weekly' | 'monthly'
export interface Rule { id: string; name: string; what: string; effect: string; cadence: Cadence; level: 'safe' | 'review'; admin: boolean; dev: boolean; ageDays: number; kind: '' | Kind }
export type Kind = 'build' | 'setup' | 'dup' | 'zip' | 'backup' | 'big' | 'log' | 'dev'
export interface DeepItem { id: string; rule: string; kind: Kind; name: string; path: string; bytes: number; files: number; count: number; newest: string; dir: boolean; drives: Record<string, number>; newer: string; where: string; group: string; keep: boolean; pick: boolean; backup: boolean; locked: boolean; note: string; needs: string[] | null; inside: string; loose: boolean; blocked: string }
export interface DeepProgress { files: number; bytes: number; comparing: boolean; read: number; total: number }
export interface DeepDone { id: string; items: DeepItem[]; seconds: number; part: boolean; files: number; bytes: number; room: Record<string, number>; notes: string[] }
export interface Result { id: string; bytes: number; count: number; blockedBy: string; needsAdmin: boolean; needsAccess: boolean; partial: boolean; fresh: number; kept: number; keptBytes: number; drives: Record<string, number> }
export interface Unit { path: string; name: string; label: string; bytes: number; files: number; newest: string; dir: boolean }
export interface Disk { root: string; drive: string; label: string; total: number; free: number; system: boolean; on: boolean }
export interface Plan { enabled: boolean; time: string; weekday?: number; day?: number }
export interface Schedule { daily: Plan; weekly: Plan; monthly: Plan; onlyBelowGB: number; notify: boolean }
export interface Settings { version: number; tempAgeDays: number; theme: 'system' | 'light' | 'dark'; language: 'system' | 'vi' | 'en'; drivesOff: string[]; exclusions: string[]; autoOff: string[]; unpicked: string[]; askSafe: boolean; keepLost: boolean; schedule: Schedule }
export interface State { version: string; home: string; os: 'Windows' | 'macOS'; language: 'vi' | 'en'; unit: number; disks: Disk[]; access: boolean; settings: Settings; settingsError: string; rules: Rule[]; deepRules: Rule[]; elevated: boolean; sandbox: boolean; dataDir: string }
export interface Item { id: string; bytes: number; trashed: number; count: number; skipped: number; reason: string }
export interface Run { id: string; trigger: 'manual' | 'deep' | Cadence; started: string; seconds: number; bytes: number; trashed: number; count: number; skipped: number; drives?: Record<string, number>; cancelled: boolean; failed: boolean; note: string; items: Item[]; hasLog: boolean }
export interface TaskState { cadence: Cadence; registered: boolean; stale: boolean; next: string | null }
export interface ScheduleInfo { settings: Settings; states: TaskState[] }
export interface Progress { id: string; bytes: number; processed: number; total: number }
export interface ScanDone { scanId: string; seconds: number; error: string; stale: boolean; stamp: string }
export interface CleanDone { run: Run; disks: Disk[]; error: string }
export interface SweepDone extends CleanDone { items: DeepItem[]; room: Record<string, number> }

export interface Entry { path: string; name: string; bytes: number; files: number; dir: boolean; denied: boolean; part: boolean }
export interface UsagePage { path: string; part: boolean; bytes: number; files: number; denied: number; entries: Entry[]; total: number }
export interface UsageDone { root: string; seconds: number; part: boolean; error: string }
export type Patch = Partial<Pick<Settings, 'tempAgeDays' | 'theme' | 'askSafe' | 'keepLost' | 'language' | 'unpicked'>>

export interface Api {
  GetState(): Promise<State>
  StartScan(): Promise<void>
  CancelJob(): Promise<void>
  GetUnits(id: string): Promise<{ units: Unit[]; total: number }>
  StartClean(scanId: string, ids: string[]): Promise<void>
  SaveSettings(p: Patch): Promise<Settings>
  ResetSettings(): Promise<Settings>
  EditFolder(path: string, add: boolean): Promise<Settings>
  SetDrive(root: string, on: boolean): Promise<Settings>
  Stamp(): Promise<string>
  OpenBroken(): Promise<void>
  Exclude(path: string): Promise<Settings>
  GetSchedule(): Promise<ScheduleInfo>
  SaveSchedule(s: Schedule, autoOff: string[]): Promise<ScheduleInfo>
  GetHistory(): Promise<Run[]>
  OpenLog(id: string): Promise<void>
  Reveal(ruleId: string, path: string): Promise<void>
  PickFolder(title: string): Promise<string>
  RelaunchElevated(): Promise<void>
  OpenAccess(): Promise<void>
  OpenHome(): Promise<void>
  StartUsage(root: string): Promise<void>
  CancelUsage(): Promise<void>
  GetUsage(path: string): Promise<UsagePage>
  GetBigFiles(): Promise<Entry[]>
  RevealUsage(path: string): Promise<void>
  StartDeep(): Promise<void>
  CancelDeep(): Promise<void>
  StartSweep(id: string, items: string[], forever: boolean): Promise<void>
  RevealDeep(id: string): Promise<void>
  OpenTrash(): Promise<void>
}
export interface Bridge { api: Api; on(name: string, cb: (data: any) => void): void }
