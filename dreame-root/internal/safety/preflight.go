package safety

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"dreame-root/internal/ui"
)

// RunPreflight displays an interactive checklist. Each item must be confirmed
// with 'y'. Any 'n' aborts with an error indicating which check failed.
func RunPreflight(items []string) error {
	reader := bufio.NewReader(os.Stdin)

	ui.Header("PRE-FLIGHT CHECKLIST")

	for i, item := range items {
		fmt.Printf("  [%d/%d] %s\n", i+1, len(items), item)
		fmt.Print("         Confirm (y/n): ")

		input, err := reader.ReadString('\n')
		if err != nil {
			return fmt.Errorf("read input: %w", err)
		}

		input = strings.TrimSpace(strings.ToLower(input))
		if input != "y" && input != "yes" {
			return fmt.Errorf("pre-flight check failed: %s", item)
		}

		ui.Success("Confirmed")
	}

	fmt.Println()
	ui.Success("All pre-flight checks passed")
	return nil
}
