export default function Home() {
  return (
    <main className="min-h-screen bg-[#0b0e14] text-[#e6edf3] selection:bg-cyan-500/30 selection:text-cyan-200">
      <div className="mx-auto max-w-3xl px-6 py-16 sm:py-24 space-y-16">
        {/* Header / Concept Thesis */}
        <header className="space-y-5 border-b border-slate-800/80 pb-10">
          <div className="inline-flex items-center gap-2 rounded-full border border-cyan-500/30 bg-cyan-500/10 px-3 py-1 font-mono text-xs text-cyan-300">
            <span>v1 Design Concept</span>
            <span className="text-slate-500">•</span>
            <span>Windows (WSL2) &amp; Linux → Omarchy</span>
          </div>

          <h1 className="text-3xl font-semibold tracking-tight text-white sm:text-4xl">
            Omarchy Setup Scanner &amp; Auto-Config
          </h1>

          <p className="text-base leading-relaxed text-slate-300 sm:text-lg">
            Switching to Omarchy shouldn&apos;t mean spending hours rebuilding
            your terminal, themes, dev runtimes, AI coding agents, and Git
            repositories from scratch. This concept adds a pre-install scanner
            and a first-login hydration pipeline on top of Omarchy&apos;s
            existing <code className="font-mono text-cyan-300">cidata</code>{" "}
            unattended install.
          </p>
        </header>

        {/* The Bottleneck */}
        <section className="space-y-4">
          <h2 className="font-mono text-xs uppercase tracking-wider text-slate-400">
            01 / The Bottleneck
          </h2>
          <div className="grid gap-4 sm:grid-cols-3">
            <div className="rounded-lg border border-slate-800 bg-slate-900/40 p-4 space-y-2">
              <h3 className="text-sm font-medium text-white">
                Manual Re-Setup
              </h3>
              <p className="text-sm leading-relaxed text-slate-400">
                Reinstalling runtimes, cloning repos, and reconfiguring AI tools
                like Claude, Cursor, and Vibe CLI blocks users from switching.
              </p>
            </div>
            <div className="rounded-lg border border-slate-800 bg-slate-900/40 p-4 space-y-2">
              <h3 className="text-sm font-medium text-white">
                Limited <code className="font-mono text-cyan-300">cidata</code>
              </h3>
              <p className="text-sm leading-relaxed text-slate-400">
                Omarchy&apos;s unattended install handles disk, user, and
                timezone—but not themes, dev tools, or user-space configs.
              </p>
            </div>
            <div className="rounded-lg border border-slate-800 bg-slate-900/40 p-4 space-y-2">
              <h3 className="text-sm font-medium text-white">
                Broken Raw Restores
              </h3>
              <p className="text-sm leading-relaxed text-slate-400">
                Copying raw <code className="font-mono text-slate-300">~</code>{" "}
                or <code className="font-mono text-slate-300">.config</code>{" "}
                files across OSes breaks Omarchy theme menus and Hyprland
                defaults.
              </p>
            </div>
          </div>
        </section>

        {/* How It Works */}
        <section className="space-y-5">
          <h2 className="font-mono text-xs uppercase tracking-wider text-slate-400">
            02 / How It Works (Two-Stage Architecture)
          </h2>

          <div className="space-y-4">
            <div className="rounded-lg border border-slate-800 bg-slate-900/40 p-5 space-y-2">
              <div className="flex items-center justify-between">
                <h3 className="text-base font-medium text-white">
                  1. Scan on Source OS (
                  <code className="font-mono text-cyan-300">omarchy-scan</code>)
                </h3>
                <span className="font-mono text-xs text-slate-500">
                  Go static binary
                </span>
              </div>
              <p className="text-sm leading-relaxed text-slate-300">
                Runs pre-flight checks (Secure Boot, AHCI vs. RAID, dirty/local
                Git repos, HTTPS-only remotes) and prints a plain-English
                summary. Captures visual intent, mapped apps, runtimes, and Git
                remotes into OS-agnostic JSON, and seals SSH keys,{" "}
                <code className="font-mono text-slate-200">.gitconfig</code>,
                and allowlisted AI configs into an{" "}
                <code className="font-mono text-cyan-300">age -p</code>{" "}
                encrypted <code className="font-mono text-cyan-300">vault.age</code>.
              </p>
            </div>

            <div className="rounded-lg border border-slate-800 bg-slate-900/40 p-5 space-y-2">
              <div className="flex items-center justify-between">
                <h3 className="text-base font-medium text-white">
                  2. Fast Unattended Install (
                  <code className="font-mono text-cyan-300">archinstall</code>)
                </h3>
                <span className="font-mono text-xs text-slate-500">
                  Zero network wait
                </span>
              </div>
              <p className="text-sm leading-relaxed text-slate-300">
                <code className="font-mono text-slate-200">archinstall</code>{" "}
                stays untouched beyond copying{" "}
                <code className="font-mono text-slate-200">
                  cidata:/omarchy-setup/
                </code>{" "}
                into{" "}
                <code className="font-mono text-slate-200">
                  ~/.local/state/omarchy-setup/
                </code>{" "}
                and adding a one-time Hyprland autostart hook.
              </p>
            </div>

            <div className="rounded-lg border border-slate-800 bg-slate-900/40 p-5 space-y-2">
              <div className="flex items-center justify-between">
                <h3 className="text-base font-medium text-white">
                  3. First-Login Hydration (
                  <code className="font-mono text-cyan-300">
                    omarchy-auto-setup
                  </code>
                  )
                </h3>
                <span className="font-mono text-xs text-slate-500">
                  Offline → Online
                </span>
              </div>
              <p className="text-sm leading-relaxed text-slate-300">
                <strong>Phase A (Offline):</strong> Generates an Omarchy theme
                from{" "}
                <code className="font-mono text-slate-200">
                  /usr/share/omarchy/themes/
                </code>{" "}
                templates, activates it with{" "}
                <code className="font-mono text-cyan-300">
                  omarchy-theme-set
                </code>
                , sets Waybar bar position, and applies HiDPI scaling.{" "}
                <strong>Phase B (Terminal Wizard):</strong> Connects Wi-Fi if
                offline, unlocks{" "}
                <code className="font-mono text-cyan-300">vault.age</code> once,
                installs mapped <code className="font-mono text-slate-200">pacman</code>{" "}
                packages + <code className="font-mono text-slate-200">mise</code>{" "}
                runtimes non-fatally, and clones SSH Git repos with{" "}
                <code className="font-mono text-cyan-300">retry</code> and{" "}
                <code className="font-mono text-cyan-300">rollback-theme</code>.
              </p>
            </div>
          </div>
        </section>

        {/* Scope: In vs Out */}
        <section className="space-y-4">
          <h2 className="font-mono text-xs uppercase tracking-wider text-slate-400">
            03 / Deliberate v1 Scope
          </h2>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="rounded-lg border border-emerald-500/20 bg-emerald-950/10 p-5 space-y-3">
              <h3 className="text-sm font-medium text-emerald-300">
                Included in v1
              </h3>
              <ul className="space-y-2 text-sm text-slate-300">
                <li>• Windows (native + WSL2) and Linux</li>
                <li>• Wallpaper, palette, font, bar position, HiDPI scale</li>
                <li>• Curated Arch packages + mise runtimes</li>
                <li>• SSH Git remotes + allowlisted AI configs in vault.age</li>
                <li>• Idempotent retry &amp; pre-migration theme rollback</li>
              </ul>
            </div>

            <div className="rounded-lg border border-slate-800 bg-slate-900/40 p-5 space-y-3">
              <h3 className="text-sm font-medium text-slate-300">
                Explicitly Cut from v1
              </h3>
              <ul className="space-y-2 text-sm text-slate-400">
                <li>• macOS support (deferred to v2)</li>
                <li>• Raw USB ISO flashing / hybrid partition editing</li>
                <li>• Browser profiles, cookies &amp; DPAPI sessions</li>
                <li>• Arbitrary dotfiles.tar.gz &amp; setup_script.sh</li>
                <li>• Unattended AUR builds &amp; global npm/pip dumps</li>
              </ul>
            </div>
          </div>
        </section>

        {/* Bundle Contract */}
        <section className="space-y-4">
          <h2 className="font-mono text-xs uppercase tracking-wider text-slate-400">
            04 / Bundle Contract &amp; Recovery CLI
          </h2>
          <div className="rounded-lg border border-slate-800 bg-[#07090d] p-5 font-mono text-xs leading-relaxed text-slate-300 overflow-x-auto">
            <pre>{`cidata:/omarchy-setup/
├── setup_profile.json   # hardware, canonical_apps, runtimes, git_repos
├── style_profile.json   # mode, wallpaper_file, font, bar_position, palette
├── backgrounds/         # copied wallpaper asset
└── vault.age            # age -p encrypted .tar.gz (ssh, gitconfig, AI configs)

# First-login & recovery commands on Omarchy
omarchy-auto-setup status
omarchy-auto-setup retry
omarchy-auto-setup rollback-theme`}</pre>
          </div>
        </section>

        <footer className="border-t border-slate-800/80 pt-6 text-xs text-slate-500 flex flex-wrap items-center justify-between gap-2">
          <span>Omarchy Setup Scanner &amp; Auto-Config — v1 Concept</span>
          <span className="font-mono">docs/designs/omarchy-auto-setup.md</span>
        </footer>
      </div>
    </main>
  );
}
