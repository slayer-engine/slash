# 10-rash-sextants.tape: the viewer. rash draws the scene in the terminal
# as coloured sextants; W A S D orbit, R resets, Q leaves. Then the same
# viewer outside a session, with `slash preview`. No model and no Azazel
# draw is needed for the viewer. Recorded with vhs
# (github.com/charmbracelet/vhs).
#
# Run it from the clone root, with slash and slayer built in the tour
# (see README.md):
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/10-rash-sextants.tape
#
# It writes doc/tutorials/media/10-rash-sextants.gif.

Output doc/tutorials/media/10-rash-sextants.gif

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
Type@2ms 'source "$TOUR/tour-env.sh"; clear'
Enter
Sleep 800ms
Show

Type "slash rash planetary gearbox"
Sleep 500ms
Enter
Wait+Line /rash> *$/
Sleep 1500ms

# show: the viewer on the scene in hand. Orbit with the keys, reset, leave.
Type "show"
Sleep 800ms
Enter
Wait+Screen@45s /pane size/
Sleep 2500ms
Type "w"
Sleep 1500ms
Type "a"
Sleep 1500ms
Type "s"
Sleep 1500ms
Type "d"
Sleep 1500ms
Type "r"
Sleep 2s
Type "q"
Wait+Line /rash.*> *$/
Sleep 1s

# preview with a caption under the picture.
Type "preview planetary gearbox"
Sleep 800ms
Enter
Wait+Screen@45s /pane size/
Sleep 3500ms
Type "q"
Wait+Line /rash.*> *$/
Sleep 1s

# preview with one colour glyph laid over it.
Type "preview emoji 1F30A"
Sleep 800ms
Enter
Wait+Screen@45s /pane size/
Sleep 3500ms
Type "q"
Wait+Line /rash.*> *$/
Sleep 1s

Type "exit"
Sleep 500ms
Enter
Sleep 1s

# Outside a session: one scene file, a named camera, a label.
Type 'slash preview $TOUR/console.set.yaml --camera front --label "Letters and steps"'
Sleep 800ms
Enter
Wait+Screen@45s /pane size/
Sleep 3500ms
Type "q"
Sleep 1500ms

Hide
Type@2ms 'tour_clean'
Enter
Sleep 400ms
