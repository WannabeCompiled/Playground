# VHS tape for recording dreame-root prep phase demo
# Run: vhs demo/prep.tape
# Note: This tape is for demo/documentation purposes.
# The prep phase requires root and network access to actually run.

Output demo/prep.gif

Set Shell "bash"
Set FontSize 14
Set Width 900
Set Height 600
Set Theme "Catppuccin Mocha"

Type "dreame-root prep --no-alt-screen --workspace /tmp/demo-workspace"
Enter
Sleep 5s
