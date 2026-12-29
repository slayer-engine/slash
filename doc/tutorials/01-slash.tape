# 01-slash.tape: opening slash, its help, Tab completion and a preview of
# a scene, recorded with vhs (github.com/charmbracelet/vhs).
#
# Run it from the root of this repository. SLAYER_TOUR is a clean slayer
# checkout with slash on the PATH, so nothing of the machine it was made on
# shows in the picture:
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/01-slash.tape
#
# It writes doc/tutorials/media/01-slash.gif. Nothing is rendered and no
# model runs: preview draws the scene in the terminal. preview keeps what
# it draws in slayer's cache, so SLAYER_CACHE must name one absolute
# folder in the environment vhs is started from.
#
# The ground is #1d1430, the dark ground slash's colours are tested
# against for contrast (roles_test.go).

Output doc/tutorials/media/01-slash.gif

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
Type "unset TMUX PROMPT_COMMAND; export PS1='tour$ ' SLAYER_CONFIG=/dev/null" Enter
Type "clear" Enter
Sleep 500ms
Show

# slash with nothing after it opens a shell at the checkout root.
Type "slash" Sleep 300ms Enter
Wait+Line /slash .* >/
Sleep 2500ms

# One page that says what slash does.
Type "help slash" Sleep 300ms Enter
Wait+Screen /Tab completes commands/
Sleep 4s

# Tab completes a command; the scene is the file the checkout teaches with.
Type "prev" Sleep 400ms Tab Sleep 800ms
Type "$TOUR/console.set.yaml" Sleep 300ms Enter
Wait+Screen /WASD orbit/
Sleep 2500ms

# W A S D orbit the camera, R resets it, Q returns to the shell.
Type "d" Sleep 1500ms
Type "d" Sleep 1500ms
Type "w" Sleep 1500ms
Type "a" Sleep 1500ms
Type "r" Sleep 1500ms
Type "q"
Wait+Line /slash .* >/
Sleep 1500ms

Type "exit" Sleep 300ms Enter
Sleep 1s
