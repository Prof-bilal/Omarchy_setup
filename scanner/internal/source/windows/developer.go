package windows

import (
	"context"

	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/engine"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/execx"
	"github.com/Prof-bilal/Omarchy_setup/scanner/internal/source"
)

func collectDeveloperTools(ctx context.Context, commands execx.Runner, result *engine.Inventory, home string) {
	result.Setup.Runtimes = source.CollectRuntimes(ctx, commands, home, "python")
	addCoverage(result, "developer-tools", "windows", "partial", "supported runtime commands and version-manager declarations are scanned")
}
