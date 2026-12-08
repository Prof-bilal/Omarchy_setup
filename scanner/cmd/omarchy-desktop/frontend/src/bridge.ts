export interface SystemInfo {
  OS: string
  Home: string
}

export interface DetectedApp {
  ID: string
  Name: string
  Publisher: string
}

export interface Inventory {
  DetectedApps: DetectedApp[] | null
  Coverage: { Category: string; Status: string; Reason: string }[] | null
  Notes: string[] | null
  Diagnostics: { Category: string; Severity: string; Message: string }[] | null
  Setup: {
    runtimes: Record<string, string> | null
    git_repos: { target_rel_path: string; remote_url: string; branch: string }[] | null
  }
}

export interface DirectoryEntry {
  name: string
  path: string
  directory: boolean
  size: number
}

export interface CompatibilityReview {
  id: string
  name: string
  known: boolean
  note?: string
  routes: { id: string; name: string; kind: string; package: string; url: string }[]
  sources?: string[]
  verified_on?: string
}

export interface BundleInspection {
  Manifest: { selection: { sensitive_payload: { included: boolean } } }
  Verified: boolean
}

export interface FileEstimate {
  files: number
  bytes: number
  omissions: string[]
}

export interface ExportResult {
  directory: string
  bundle_id: string
  manifest_digest: string
  files: number
  sensitive: boolean
}

export interface RestoreAction {
  id: string
  title: string
  requires_net: boolean
  requires_root: boolean
}

export interface RestorePlan {
  target_id: string
  actions: RestoreAction[] | null
  preflight: { blockers?: string[] | null }
  unsupported?: string[] | null
  rollback_note: string
}

export interface RestoreReport {
  results: { action_id: string; status: string; message?: string }[] | null
}

export interface VaultRestoreReport {
  results: { name: string; status: string; message: string }[]
}

export interface EngineProgressEvent {
  Phase: string
  Status: string
  Message: string
}

export interface RestoreProgressEvent {
  action_id: string
  status: string
  message?: string
}

export interface DesktopRuntime {
  EventsOn(name: 'scan:progress' | 'export:progress', callback: (event: EngineProgressEvent) => void): () => void
  EventsOn(name: 'restore:progress', callback: (event: RestoreProgressEvent) => void): () => void
}

export interface DesktopApp {
  GetSystemInfo(): Promise<SystemInfo>
  ChooseDirectory(title: string): Promise<string>
  ChooseFiles(sourceRoot: string): Promise<string[]>
  ChooseFolder(sourceRoot: string): Promise<string[]>
  BrowseDirectory(sourceRoot: string, relative: string): Promise<DirectoryEntry[]>
  Scan(): Promise<Inventory>
  InspectBundle(dir: string): Promise<BundleInspection>
  ReviewCompatibility(detected: DetectedApp[]): Promise<CompatibilityReview[]>
  EstimateFiles(sourceRoot: string, paths: string[]): Promise<FileEstimate>
  ExportBundle(sourceRoot: string, outputDir: string, paths: string[], selectedApps: string[], selectedRuntimes: string[], selectedRepos: string[], includeSensitive: boolean, passphrase: string): Promise<ExportResult>
  BuildPlan(dir: string, targetID: string, choices: { overwrite_files: boolean; skip_packages: boolean; skip_files: boolean }): Promise<RestorePlan>
  Restore(dir: string, plan: RestorePlan, approved: boolean): Promise<RestoreReport>
  RestoreVault(dir: string, passphrase: string, approved: boolean): Promise<VaultRestoreReport>
  CancelOperation(): Promise<void>
}

export interface DesktopBridge {
  main: { App: DesktopApp }
}

declare global {
  interface Window {
    go: DesktopBridge
    runtime: DesktopRuntime
  }
}
