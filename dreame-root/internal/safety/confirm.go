package safety

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/fatih/color"
)

// ConfirmDangerous displays a prompt in bold red and requires the user to type
// the exact requiredWord to proceed. Any other input aborts.
func ConfirmDangerous(prompt, requiredWord string) error {
	bold := color.New(color.FgRed, color.Bold)

	fmt.Println()
	bold.Println("╔══════════════════════════════════════════════════════════╗")
	bold.Println("║                    ⚠ DANGER ZONE ⚠                     ║")
	bold.Println("╚══════════════════════════════════════════════════════════╝")
	fmt.Println()
	bold.Println(prompt)
	fmt.Printf("\nType \"%s\" to proceed (anything else aborts): ", requiredWord)

	reader := bufio.NewReader(os.Stdin)
	input, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("read confirmation: %w", err)
	}

	input = strings.TrimSpace(input)
	if input != requiredWord {
		return fmt.Errorf("aborted: expected \"%s\", got \"%s\"", requiredWord, input)
	}

	return nil
}
