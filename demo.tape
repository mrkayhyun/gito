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
Set CursorBlink false

# Create a local-only example with two changes far enough apart for two hunks
# and two merged feature branches.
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
Hide
Type "q"
Sleep 300ms
Type@1ms "clear" Enter
Sleep 300ms
Show

# Find the earlier timeout change and open its patch.
Type "gito log" Enter
Wait+Screen /9 commits/
Sleep 1600ms
Type "/"
Sleep 400ms
Type@140ms "timeout"
Wait+Screen /1 . 9 commits/
Sleep 1100ms
Enter
Sleep 600ms
Enter
Wait+Screen /diff --git/
Sleep 2200ms
Hide
Type "q"
Sleep 300ms
Type "q"
Sleep 300ms
Type@1ms "clear" Enter
Sleep 300ms
Show

# See both feature branches and their merges as lanes.
Type "gito graph" Enter
Wait+Screen /gito graph/
Sleep 3000ms
Hide
Type "q"
Sleep 300ms
Type@1ms "clear" Enter
Sleep 300ms
Show

# Merges carry a badge in the log; t adds the lanes, m keeps only merges.
Type "gito log" Enter
Wait+Screen /merge ×2 ← feature\/metrics/
Sleep 2400ms
Type "t"
Wait+Screen /· graph/
Sleep 2400ms
Type "t"
Sleep 600ms
Type "m"
Wait+Screen /--merges/
Sleep 1800ms

# Open the merge and step from the combined diff to each parent.
Enter
Wait+Screen /combined diff of all parents/
Sleep 1500ms
Type "p"
Wait+Screen /parent 1 of 2/
Sleep 2000ms
Type "p"
Wait+Screen /parent 2 of 2/
Sleep 2200ms
Hide
Type "q"
Sleep 300ms
Type "q"
Sleep 300ms
Type@1ms "exit" Enter
Sleep 350ms
