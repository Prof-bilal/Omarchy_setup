package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/apps"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/profile"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/scan"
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
	flag.Parse()
	if flag.NArg() != 0 || (runtime.GOOS != "windows" && *winget != "") || (*noninteractive && !*yes) || (*passFile != "" && *passEnv != "") || (!*secrets && (*passFile != "" || *passEnv != "")) || (*noninteractive && *secrets && *passFile == "" && *passEnv == "") {
		return errors.New("invalid export options: see omarchy-scan -help")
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
	dest := filepath.Join(*out, profile.Directory)
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return errors.New("output already exists or is inaccessible")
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

func cidata(ctx context.Context) []string {
	var result []string
	commands := execx.OSRunner{}
	if runtime.GOOS == "windows" {
		raw, _ := commands.Output(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Get-Volume -FileSystemLabel cidata | Where-Object DriveLetter | ForEach-Object { $_.DriveLetter }")
		for _, letter := range strings.Fields(string(raw)) {
			if len(letter) == 1 {
				result = append(result, letter+`:\`)
			}
		}
		return result
	}
	raw, _ := commands.Output(ctx, "lsblk", "-nr", "-o", "LABEL,MOUNTPOINT")
	for _, line := range strings.Split(string(raw), "\n") {
		label, mount, ok := strings.Cut(line, " ")
		if ok && strings.EqualFold(label, "cidata") && strings.HasPrefix(mount, "/") {
			result = append(result, strings.ReplaceAll(mount, `\x20`, " "))
		}
	}
	return result
}
