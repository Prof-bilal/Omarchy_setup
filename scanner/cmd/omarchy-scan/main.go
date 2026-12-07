package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/gunner"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/scan"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/selection"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/source/linux"
	sourcewindows "github.com/Prof-bilal/Omarchy_setup/scanner/internal/source/windows"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/vault"
	"golang.org/x/term"
)

var aborted = errors.New("export cancelled")

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := runContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, aborted) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run() error {
	return runContext(context.Background())
}

func runContext(ctx context.Context) error {
	out := flag.String("out", "", "existing output directory or mounted cidata volume")
	noninteractive := flag.Bool("non-interactive", false, "disable prompts")
	yes := flag.Bool("yes", false, "approve export")
	secrets := flag.Bool("include-vault", false, "include SSH keys, portable Git settings and supported AI configs")
	passFile := flag.String("passphrase-file", "", "read vault passphrase from a file")
	passEnv := flag.String("passphrase-env", "", "read vault passphrase from this environment variable")
	bar := flag.String("bar", "", "override bar position (top or bottom)")
	winget := flag.String("winget-export", "", "read an optional existing WinGet export JSON on Windows")
	universal := flag.Bool("bundle", false, "also export verified universal migration-bundle")
	resume := flag.String("resume-export", "", "resume the named pending directory under --out with the same --bundle export choices")
	filesFlag := flag.String("files", "", "comma-separated home-relative files or directories (use . for visible home entries)")
	inspectDir := flag.String("inspect-bundle", "", "verify an existing migration-bundle directory and exit")
	singleBoot := flag.Bool("single-boot", false, "generate single-boot Gunner user_configuration.json from current Omarchy host")
	targetDisk := flag.String("target-disk", "", "target block device (/dev/...) to wipe on single-boot reinstall")
	preflight := flag.Bool("preflight", false, "print Windows dual-boot readiness checks as JSON and exit")
	flag.Parse()
	if *preflight {
		if runtime.GOOS != "windows" {
			return errors.New("--preflight requires Windows")
		}
		if flag.NFlag() != 1 || flag.NArg() != 0 {
			return errors.New("--preflight must be used on its own")
		}
		report := sourcewindows.RunPreflight(ctx, execx.OSRunner{})
		if err := ctx.Err(); err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	if *inspectDir != "" {
		res, err := (engine.ExportService{}).InspectBundle(ctx, *inspectDir)
		if err != nil {
			return err
		}
		fmt.Printf("Verified bundle %s (files=%d, payloads=%d, digest=%s)\n", res.Manifest.BundleID, len(res.Manifest.Selection.Files), res.Manifest.Integrity.PayloadCount, res.Manifest.Integrity.ManifestDigest)
		return nil
	}
	if flag.NArg() != 0 || (runtime.GOOS != "windows" && *winget != "") || (*noninteractive && !*yes) || (*passFile != "" && *passEnv != "") || (!*secrets && (*passFile != "" || *passEnv != "")) || (*noninteractive && *secrets && *passFile == "" && *passEnv == "") {
		return errors.New("invalid export options: see omarchy-scan -help")
	}
	if *resume != "" && !*universal {
		return errors.New("--resume-export requires --bundle and the original export choices")
	}
	if *out == "" {
		volumes := cidata(ctx)
		if len(volumes) != 1 {
			return errors.New("specify --out when exactly one CIDATA volume cannot be detected")
		}
		*out = volumes[0]
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	var singleBootConfig gunner.UserConfiguration
	var singleBootSnapshot *linux.OmarchySnapshot
	var expectedFiles *selection.Result
	var relPaths []string
	for _, p := range strings.Split(*filesFlag, ",") {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			relPaths = append(relPaths, trimmed)
		}
	}
	if *singleBoot {
		if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || !*universal || !*secrets || len(relPaths) == 0 || *targetDisk == "" {
			return errors.New("--single-boot requires x86-64 Linux, --target-disk, --bundle, --include-vault and an explicit --files selection")
		}
		stagePath, err := filepath.Abs(*out)
		if err != nil {
			return err
		}
		stagePath, err = filepath.EvalSymlinks(stagePath)
		if err != nil {
			return err
		}
		resolvedTarget, err := filepath.EvalSymlinks(*targetDisk)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(filepath.Join(stagePath, gunner.ConfigFile)); !errors.Is(err, os.ErrNotExist) {
			return errors.New("Gunner configuration already exists or is inaccessible")
		}
		commands := execx.OSRunner{}
		snapshot, err := linux.CollectOmarchySnapshot(ctx, commands)
		if err != nil {
			return err
		}
		singleBootSnapshot = &snapshot
		if err := gunner.ValidateStagingTarget(resolvedTarget, stagePath, snapshot.Disks); err != nil {
			return err
		}
		sizeResult, err := commands.Output(ctx, "lsblk", "-bdno", "SIZE", "--", resolvedTarget)
		if err != nil {
			return err
		}
		diskSize, err := strconv.ParseInt(strings.TrimSpace(string(sizeResult)), 10, 64)
		if err != nil {
			return errors.New("could not verify target disk size")
		}
		singleBootConfig, err = gunner.GenerateSingleBootConfig(snapshot, *targetDisk, diskSize)
		if err != nil {
			return err
		}
		selected, err := selection.Build(ctx, home, relPaths, selection.DefaultPolicy())
		if err != nil {
			return err
		}
		if selected.Incomplete || len(selected.Candidates) == 0 {
			return fmt.Errorf("single-boot preflight found an incomplete or empty file selection (%d files, %d omissions)", len(selected.Candidates), len(selected.Omissions))
		}
		expectedFiles = &selected
		fmt.Printf("Single-boot file selection: %d files, %d bytes, %d policy omissions\n", len(selected.Candidates), selected.TotalBytes, len(selected.Omissions))
		var largest int64
		for _, file := range selected.Candidates {
			largest = max(largest, file.Size)
		}
		if *resume == "" {
			df, err := commands.Output(ctx, "df", "-B1", "--output=avail,fstype", "--", stagePath)
			if err != nil {
				return err
			}
			if err := gunner.CheckStagingDF(df, selected.TotalBytes, largest); err != nil {
				return err
			}
		}
		*out = stagePath
	}
	dest := filepath.Join(*out, profile.Directory)
	if *resume == "" {
		if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
			return errors.New("output already exists or is inaccessible")
		}
	}
	r, err := (engine.ScanService{Scanner: scan.Collector{}}).Scan(ctx, engine.ScanRequest{Home: home}, nil)
	if err != nil {
		return err
	}
	input := bufio.NewReader(os.Stdin)
	if *winget != "" {
		f, err := os.Open(*winget)
		if err != nil {
			return err
		}
		detected, err := scan.ParseWinGet(f)
		f.Close()
		if err != nil {
			return err
		}
		r.DetectedApps = append(r.DetectedApps, detected...)
	}
	var appPlan apps.Plan
	if *bar != "" {
		r.Style.Bar = *bar
	}
	for _, note := range r.Notes {
		fmt.Println(note)
	}
	fmt.Printf("Apps: %v\nRuntimes: %v\nAppearance: %s, %s bar\n", r.Setup.Apps, r.Setup.Runtimes, r.Style.Mode, r.Style.Bar)
	if runtime.GOOS == "windows" {
		appPlan, err = reviewApps(r.DetectedApps, input, os.Stdout, !*yes && !*noninteractive && term.IsTerminal(int(os.Stdin.Fd())))
		if err != nil {
			return err
		}
	}
	for _, r := range r.Setup.Repos {
		fmt.Printf("Repository: %s (%s)\n", r.Path, r.Auth)
	}
	var entries []vault.Entry
	if *secrets {
		entries, err = vault.CollectContext(ctx, r.Homes, execx.OSRunner{})
		if err != nil {
			return err
		}
		for _, entry := range entries {
			fmt.Println("Vault:", entry.Name)
			if rel, ok := strings.CutPrefix(entry.Name, "ai_configs/"); ok {
				r.Setup.AI = append(r.Setup.AI, profile.AI{Tool: profile.AIPaths[rel], Path: rel})
			}
		}
		if singleBootSnapshot != nil {
			entries = append(entries, vault.SystemEntries(singleBootSnapshot.SystemFiles)...)
		}
	}
	if !*yes {
		fmt.Print("Export the listed setup? [y/N] ")
		answer, _ := input.ReadString('\n')
		if !strings.EqualFold(strings.TrimSpace(answer), "y") {
			return aborted
		}
	}
	pass := ""
	if len(entries) > 0 {
		pass, err = readPass(*passFile, *passEnv)
		if err != nil {
			return err
		}
	}
	if *resume == "" {
		exported, err := (engine.ExportService{}).Export(ctx, engine.ExportRequest{
			OutputDir: *out, Inventory: r, AppPlan: appPlan, Vault: entries, Passphrase: pass,
		}, nil)
		if err != nil {
			return err
		}
		for _, diagnostic := range exported.Diagnostics {
			fmt.Println(diagnostic.Message)
		}
		fmt.Println("Exported", exported.Directory)
	}
	if *universal {
		uRes, err := (engine.ExportService{}).ExportUniversal(ctx, engine.UniversalExportRequest{
			OmarchySnapshot: singleBootSnapshot,
			ExpectedFiles:   expectedFiles,
			Resume:          *resume,
			OutputDir:       *out,
			SourceRoot:      home,
			RelPaths:        relPaths,
			Inventory:       r,
			AppPlan:         appPlan,
			Vault:           entries,
			Passphrase:      pass,
		}, nil)
		if err != nil {
			return err
		}
		fmt.Printf("Exported verified universal bundle %s (files=%d, omissions=%d)\n",
			uRes.Directory, len(uRes.Manifest.Selection.Files), len(uRes.Manifest.Omissions))
		for _, omission := range uRes.Manifest.Omissions {
			fmt.Printf("  Omission [%s]: %s\n", omission.Category, omission.Reason)
		}
		if *singleBoot {
			if len(uRes.Manifest.Selection.Files) != len(expectedFiles.Candidates) {
				return errors.New("selected files were omitted; Gunner configuration was not generated")
			}
			singleBootConfig.Install["migration_manifest_digest"] = uRes.Manifest.Integrity.ManifestDigest
			if err := gunner.WriteUserConfiguration(*out, singleBootConfig); err != nil {
				return err
			}
			fmt.Printf("Generated single-boot Gunner config %s (target=%s)\n",
				filepath.Join(*out, gunner.ConfigFile), singleBootConfig.TargetDisk)
		}
	}
	return nil
}

func readPass(file, env string) (string, error) {
	var pass string
	switch {
	case file != "":
		data, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		pass = strings.TrimRight(string(data), "\r\n")
	case env != "":
		pass = os.Getenv(env)
	default:
		fmt.Fprint(os.Stderr, "New vault passphrase: ")
		input, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		fmt.Fprint(os.Stderr, "Confirm vault passphrase: ")
		confirm, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		if string(input) != string(confirm) {
			return "", errors.New("passphrases differ")
		}
		pass = string(input)
	}
	if pass == "" {
		return "", errors.New("empty vault passphrase")
	}
	return pass, nil
}
