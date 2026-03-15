package tui

// InstructionsModel wraps instruction text in a styled box.
// For simplicity, this is a string renderer rather than a full viewport
// (scrolling can be added later if needed).
type InstructionsModel struct {
	Title   string
	Content string
}

// NewInstructions creates an instructions display.
func NewInstructions(title, content string) InstructionsModel {
	return InstructionsModel{Title: title, Content: content}
}

// View renders the instructions in a styled box.
func (m InstructionsModel) View() string {
	var s string
	if m.Title != "" {
		s += StyleBold.Render(m.Title) + "\n\n"
	}
	s += m.Content
	return StyleInstructionBox.Render(s)
}
