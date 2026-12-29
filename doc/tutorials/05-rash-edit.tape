# 05-rash-edit.tape: edit turns in rash, answered from a replay file so
# no model runs: one the checker refuses, one that applies and is drawn
# through Azazel, then keep, log, undo, redo and a turn that is declined.
# Recorded with vhs (github.com/charmbracelet/vhs).
#
# Run it from the clone root, with slash and slayer built in the tour and an
# Azazel worker running on the tour's queue (see README.md):
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/05-rash-edit.tape
#
# It writes doc/tutorials/media/05-rash-edit.gif, and a hidden step copies
# the picture the applied turn drew to doc/tutorials/media/05-rash-edit.png.
# The scene and the replay beside this file are copies of slash's own test
# fixtures (human.set.yaml and rash-replay.jsonl); the replay answers a
# request only when its words and the scene's state match, so the sentences
# typed below are the replay's own. The checker runs the tour's bin/slayer.

Output doc/tutorials/media/05-rash-edit.gif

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

# Open the scene. refine copies it into a session folder; the original is
# never written. The replay stands in for the model.
Type 'slash refine $TOUR/rash-body.set.yaml --replay $TOUR/rash-body.replay.jsonl'
Sleep 500ms
Enter
Wait+Line /rash> *$/
Sleep 1500ms

# A turn the checker refuses: the bounds verdict says why, and nothing
# is applied or drawn.
Type "Make the hips ten times wider."
Sleep 800ms
Enter
Wait+Screen@30s /bounds failed/
Sleep 5s

# A turn that applies: the turn's line, the action's line, the verdicts,
# and the draw Azazel is queued to make.
Type "Set the hip breadth multiplier to 1.04, keeping shoulder breadth unchanged."
Sleep 800ms
Enter
Wait+Screen@30s /Azazel job/
Sleep 4s

# Keep it, then the history, then undo and redo.
Type "keep"
Sleep 800ms
Enter
Sleep 1500ms
Type "log"
Sleep 800ms
Enter
Sleep 2s
Type "undo"
Sleep 800ms
Enter
Wait+Screen@90s /undid turn/
Sleep 12s
Type "redo"
Sleep 800ms
Enter
Sleep 15s

# A request that is not an edit: declined, and the scene is unchanged.
Type "What colour are the eyes?"
Sleep 800ms
Enter
Sleep 6s

Type "exit"
Sleep 500ms
Enter
Sleep 600ms

# Hidden: wait for the applied turn's draw, keep its picture beside the
# GIF, and remember its job number for the next command.
Hide
Type@2ms 'n=0; until f=$(grep -lE "^wrote $TOUR_RENDERS.*turn-[0-9]+.png" "$SLAYER_QUEUE"/*.log 2>/dev/null | head -1); [ -n "$f" ] || [ $n -gt 90 ]; do n=$((n+1)); sleep 2; done; PNG=$(sed -n "s/^wrote //p" "$f" | head -1); cp "$PNG" "$TOUR/media/05-rash-edit.png"; J=$(basename "$f"); J=$((10#${J%%.*})); sleep 2; clear'
Enter
Wait@200s /tour\$ *$/
Sleep 500ms
Show

# The queue's own word on that draw.
Type 'slash render-status $J'
Sleep 800ms
Enter
Wait+Screen /succeeded/
Sleep 4s

Hide
Type@2ms 'tour_clean'
Enter
Sleep 400ms
