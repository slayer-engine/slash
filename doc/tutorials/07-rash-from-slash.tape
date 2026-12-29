# 07-rash-from-slash.tape: the same loop three ways in. Inside slash's own
# prompt, `refine FILE` and `rash --scene FILE --replay FILE` open it, and
# `slash refine --dry-run FILE` from the shell says what it would do and
# does nothing. No model runs; the replay answers. Recorded with vhs
# (github.com/charmbracelet/vhs).
#
# Run it from the clone root, with slash and slayer built in the tour:
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/07-rash-from-slash.tape
#
# It writes doc/tutorials/media/07-rash-from-slash.gif. A hidden step
# copies the scene and the replay beside this file into the tour's scratch
# folder and points TOUR there, so the dry run prints a folder of the tour
# and not of the person recording.

Output doc/tutorials/media/07-rash-from-slash.gif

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
Type@2ms 'source "$TOUR/tour-env.sh"; cp "$TOUR"/rash-body.set.yaml "$TOUR"/rash-body.replay.jsonl "$TOUR_RENDERS"; TOUR="$TOUR_RENDERS"; clear'
Enter
Sleep 800ms
Show

# Slash's own prompt.
Type "slash"
Sleep 500ms
Enter
Sleep 2500ms

# One way in: refine a file, from slash's prompt.
Type 'refine $TOUR/rash-body.set.yaml'
Sleep 800ms
Enter
Sleep 8s
Type "status"
Sleep 800ms
Enter
Sleep 2500ms
Type "exit"
Sleep 500ms
Enter
Sleep 1500ms

# Another: rash with a scene and a replay in place of a model.
Type 'rash --scene $TOUR/rash-body.set.yaml --replay $TOUR/rash-body.replay.jsonl'
Sleep 800ms
Enter
Sleep 8s
Type "What colour are the eyes?"
Sleep 800ms
Enter
Sleep 10s
Type "exit"
Sleep 500ms
Enter
Sleep 1500ms
Type "exit"
Sleep 500ms
Enter
Sleep 1s

# The third: from the shell, and a dry run that does nothing.
Type 'slash refine --dry-run $TOUR/rash-body.set.yaml'
Sleep 800ms
Enter
Sleep 4s

Hide
Type@2ms 'tour_clean'
Enter
Sleep 400ms
