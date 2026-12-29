# 12-rash-catalogue.tape: browse rash's catalogue of authored gadget
# specimens, open one, look at it in sextants and queue a picture of it.
# No model runs: every word here is read by code. Recorded with vhs
# (github.com/charmbracelet/vhs).
#
# Run it from the clone root, with slash and slayer built in the tour and
# the tour's Azazel worker running:
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/12-rash-catalogue.tape
#
# It writes doc/tutorials/media/12-rash-catalogue.gif, and a hidden step
# copies the picture that the queued preview drew into
# doc/tutorials/media/12-rash-catalogue.png.

Output doc/tutorials/media/12-rash-catalogue.gif

Set Shell "bash"
Set FontFamily "Iosevka Term"
Set FontSize 20
Set Width 1280
Set Height 720
Set Padding 22
Set Framerate 8
Set TypingSpeed 45ms
Set Theme { "name": "slash-dark", "background": "#1d1430", "foreground": "#f5f2ea", "selection": "#3a2d5c", "cursor": "#f5f2ea", "black": "#1d1430", "red": "#ff6e63", "green": "#00e3a0", "yellow": "#f5c85a", "blue": "#6b8cff", "magenta": "#c77dff", "cyan": "#4fd6e8", "white": "#d8d2e6", "brightBlack": "#6a5f86", "brightRed": "#ff8a80", "brightGreen": "#5ff0bd", "brightYellow": "#ffd97a", "brightBlue": "#8fa8ff", "brightMagenta": "#d9a1ff", "brightCyan": "#7fe4f0", "brightWhite": "#f5f2ea" }

Hide
Type@2ms 'source "$TOUR/tour-env.sh"; clear'
Enter
Sleep 800ms
Type@2ms 'jobstatus() { local f n; until f=$(grep -l "$TOUR_RENDERS" "$SLAYER_QUEUE"/*.log 2>/dev/null | tail -1) && [ -n "$f" ]; do sleep 2; done; f=${f##*/}; n=$((10#${f%%.*})); until slash render-status $n 2>&1 | grep -q succeeded; do sleep 2; done; slash render-status $n; }; clear'
Enter
Sleep 400ms
Show

# Open rash with no words. The catalogue answers before any model could.
Type "slash rash"
Sleep 500ms
Enter
Wait+Line /rash.*> *$/
Sleep 1s

# The families of specimen, with the word that lists each one.
Type "gadget catalog"
Sleep 800ms
Enter
Sleep 3500ms

# A family: the gas turbines scroll past, thirty-eight of them.
Type "list turbines"
Sleep 800ms
Enter
Sleep 2s
Ctrl+L
Sleep 500ms

# A smaller family, with the exact name to say.
Type "list rotary engines"
Sleep 800ms
Enter
Sleep 2500ms

# Open one specimen by the name in the list. It is authored, not asked
# of a model, and its picture is queued at once.
Type "ge lm2500"
Sleep 800ms
Enter
Wait+Line@60s /^rash> *$/
Sleep 2s
Type "status"
Sleep 800ms
Enter
Wait+Line@60s /^rash> *$/
Sleep 1500ms

# The sextant viewer: orbit with a key, then Q returns to the prompt.
Type "show"
Sleep 800ms
Enter
Wait+Screen@45s /pane size/
Sleep 1s
Type "a"
Sleep 1s
Type "q"
Wait+Line /rash.*> *$/
Sleep 1200ms

# Ask for a new sketch, then think better of it.
Type "new sketch"
Sleep 800ms
Enter
Wait+Line@60s /^rash> *$/
Sleep 1500ms
Type "cancel"
Sleep 800ms
Enter
Wait+Line@60s /^rash> *$/
Sleep 1500ms

# A queued preview: the only way to ask for a picture on purpose.
Type "queue preview"
Sleep 800ms
Enter
Wait+Line@60s /^rash> *$/
Sleep 1500ms

Type "exit"
Sleep 500ms
Enter
Sleep 1s

# Azazel says the job succeeded, and where the picture is.
Type "jobstatus"
Sleep 800ms
Enter
Wait+Line@240s /^tour\$ *$/
Sleep 2500ms

Hide
Type@2ms 'cp "$(grep -h "^wrote" "$SLAYER_QUEUE"/*.log | grep -F "$TOUR_RENDERS" | grep show- | tail -1 | cut -d" " -f2-)" "$TOUR/media/12-rash-catalogue.png"'
Enter
Sleep 400ms
Type@2ms 'tour_clean'
Enter
Sleep 400ms
