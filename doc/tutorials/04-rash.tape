# 04-rash.tape: a rash session from a stock specimen, with no model,
# recorded with vhs (github.com/charmbracelet/vhs). It opens the planetary
# gearbox, asks what is in the scene, draws it in sextants, then queues a
# real preview through Azazel and shows the job succeeding.
#
# Run it from the clone root, with slash and slayer built in the tour and an
# Azazel worker running on the tour's queue (see README.md):
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/04-rash.tape
#
# It writes doc/tutorials/media/04-rash.gif, and a hidden step copies the
# picture the preview drew to doc/tutorials/media/04-rash.png, so the PNG
# beside the GIF is the one this recording made.
#
# The ground is #1d1430, the dark ground slash's colours are tested
# against for contrast (roles_test.go).

Output doc/tutorials/media/04-rash.gif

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

# Open rash on the stock specimen. No model is asked for anything.
Type "slash rash planetary gearbox"
Sleep 500ms
Enter
Wait+Line /rash> *$/
Sleep 2500ms

# What the session holds, then what the scene holds.
Type "status"
Sleep 800ms
Enter
Wait+Screen /Active camera/
Sleep 2s
Type "what's in the scene?"
Sleep 800ms
Enter
Wait+Screen /Things/
Sleep 2500ms

# The sextant viewer: orbit a little with W A S D, then Q returns.
Type "show"
Sleep 800ms
Enter
Wait+Screen@45s /pane size/
Sleep 3s
Type "a"
Sleep 1500ms
Type "a"
Sleep 1500ms
Type "w"
Sleep 1500ms
Type "d"
Sleep 2s
Type "q"
Wait+Line /rash.*> *$/
Sleep 1s

# Queue a real preview through Azazel.
Type "queue preview"
Sleep 800ms
Enter
Wait+Screen /show-1.png/
Sleep 3s

Type "exit"
Sleep 500ms
Enter
Sleep 600ms

# Hidden: wait for the preview's job to finish, keep its picture beside
# the GIF, and remember its job number for the next command.
Hide
Type@2ms 'n=0; until f=$(grep -lE "^wrote $TOUR_RENDERS.*show-1.png" "$SLAYER_QUEUE"/*.log 2>/dev/null | head -1); [ -n "$f" ] || [ $n -gt 90 ]; do n=$((n+1)); sleep 2; done; PNG=$(sed -n "s/^wrote //p" "$f" | head -1); cp "$PNG" "$TOUR/media/04-rash.png"; J=$(basename "$f"); J=$((10#${J%%.*})); sleep 2; clear'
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
