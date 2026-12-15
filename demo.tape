# Build this checkout first. See docs/README.md for the PATH setup.
Output docs/demo.gif
Require git
Require gito
Set Shell "bash"
Set FontSize 20
Set Width 1440
Set Height 754
Set Padding 20
Set WindowBar Colorful
Set WindowBarSize 38
Set Theme "Catppuccin Mocha"
Set Framerate 12
Set TypingSpeed 65ms

# Create a local-only example with two changes far enough apart for two hunks.
Hide
Type@1ms "bash docs/demo-setup.sh || exit" Enter
Sleep 1s
Type@1ms "clear" Enter
Sleep 300ms
Type@1ms "gito" Enter
Wait+Screen /Select a command to run/
Show
Sleep 1700ms
Enter
Wait+Screen /server.toml/
Sleep 1200ms
Type "d"
Wait+Screen /Selected hunk 1/
Sleep 1800ms
Type "n"
Wait+Screen /Selected hunk 2/
Sleep 1500ms
Space
Wait+Screen /Selected hunk 1.1/
Sleep 1200ms
Type "q"
Wait+Screen /staged:1  unstaged:1/
Sleep 1900ms
Type "q"
Sleep 500ms

# Find the earlier timeout change and open its patch.
Type "gito log" Enter
Wait+Screen /5 commits/
Sleep 1600ms
Type "/"
Sleep 400ms
Type@140ms "timeout"
Wait+Screen /1 . 5 commits/
Sleep 1100ms
Enter
Sleep 600ms
Enter
Wait+Screen /diff --git/
Sleep 2600ms
Hide
Type "q"
Sleep 300ms
Type "q"
Sleep 300ms
Type@1ms "exit" Enter
Sleep 350ms
