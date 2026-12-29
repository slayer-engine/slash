# 03-code.tape: slash code, which reads a package's symbols, tests and
# coverage, recorded with vhs (github.com/charmbracelet/vhs).
#
# Run it from the root of this repository. SLAYER_TOUR is a clean slayer
# checkout with slash on the PATH, so nothing of the machine it was made on
# shows in the picture:
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/03-code.tape
#
# It writes doc/tutorials/media/03-code.gif. Nothing is built or run: the
# dry run says which test would be measured, and inspect.slash reads a
# saved coverage profile, progress.cover, in place of a test run. Mutation
# testing is left out; it takes minutes.
#
# The ground is #1d1430, the dark ground slash's colours are tested
# against for contrast (roles_test.go).

Output doc/tutorials/media/03-code.gif

Set Shell "bash"
Set FontFamily "Iosevka Term"
Set FontSize 20
Set Width 1280
Set Height 720
Set Padding 22
Set Framerate 12
Set TypingSpeed 45ms
Set Theme { "name": "slash-dark", "background": "#1d1430", "foreground": "#f5f2ea", "selection": "#3a2d5c", "cursor": "#f5f2ea", "black": "#1d1430", "red": "#ff6e63", "green": "#00e3a0", "yellow": "#f5c85a", "blue": "#6b8cff", "magenta": "#c77dff", "cyan": "#4fd6e8", "white": "#d8d2e6", "brightBlack": "#6a5f86", "brightRed": "#ff8a80", "brightGreen": "#5ff0bd", "brightYellow": "#ffd97a", "brightBlue": "#8fa8ff", "brightMagenta": "#d9a1ff", "brightCyan": "#7fe4f0", "brightWhite": "#f5f2ea" }

Hide
Type 'cd "$SLAYER_TOUR"' Enter
Type "unset TMUX PROMPT_COMMAND; export PS1='tour$ ' SLAYER_CONFIG=/dev/null; clear" Enter
Sleep 500ms
Show

# The types and methods of a package, with where each lives.
Type "slash code symbols render/progress | head" Sleep 300ms Enter
Wait+Screen /Band.Width/
Sleep 3s

# Its tests, by name.
Type "slash code tests render/progress | head" Sleep 300ms Enter
Wait+Screen /TestAMeterNeedsAClock/
Sleep 3s
Ctrl+L
Sleep 400ms

# What running one test would do, without running it.
Type "slash code test render/progress Due --dry-run" Sleep 300ms Enter
Wait+Screen /Code check test/
Sleep 3s
Ctrl+L
Sleep 400ms

# A slash script is a list of slash commands; it stops at the first that
# fails. This one reads a saved profile.
Type "slash script $TOUR/inspect.slash" Sleep 300ms Enter
Wait+Screen /Coverage Band/
Sleep 5s
