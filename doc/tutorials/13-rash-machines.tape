# 13-rash-machines.tape: machine studies that rash builds from code, with
# no model, and the requests it refuses. A seven-sided Napier Deltic, a
# Wankel with three rotors, then a count out of bounds, another out of
# bounds, and a family it does not make. Recorded with vhs
# (github.com/charmbracelet/vhs).
#
# Run it from the clone root, with slash and slayer built in the tour and
# the tour's Azazel worker running:
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/13-rash-machines.tape
#
# It writes doc/tutorials/media/13-rash-machines.gif, and a hidden step
# copies the picture that the Wankel study drew into
# doc/tutorials/media/13-rash-machines.png.

Output doc/tutorials/media/13-rash-machines.gif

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
Type@2ms 'jobstatus() { local f n; until f=$(grep -l "$TOUR_RENDERS" "$SLAYER_QUEUE"/*.log 2>/dev/null | tail -1) && [ -n "$f" ]; do sleep 2; done; f=${f##*/}; n=$((10#${f%%.*})); until slash render-status $n 2>&1 | grep -q succeeded; do sleep 2; done; slash render-status $n; }; clear'
Enter
Sleep 400ms
Show

# Open rash with no words, and ask for a machine. The seven sides and the
# opposed pistons are built by code, not drawn by a model.
Type "slash rash"
Sleep 500ms
Enter
Wait+Line /rash.*> *$/
Sleep 1500ms
Type "new sketch a 7-sided Napier Deltic"
Sleep 800ms
Enter
Wait+Line /^rash> *$/
Sleep 4s

# Another machine in the same session: a Wankel with three rotors on one
# shaft.
Type "new sketch a Wankel with 3 rotors"
Sleep 800ms
Enter
Wait+Line /^rash> *$/
Sleep 4s

# The bounds: a count rash will not build is refused, with the range.
Type "new sketch a Wankel with 99 rotors"
Sleep 800ms
Enter
Sleep 3s
Type "new sketch a Deltic with 2 sides"
Sleep 800ms
Enter
Sleep 3s

# A family outside the catalogue is refused too, and rash says why.
Type "new sketch an electric motor"
Sleep 800ms
Enter
Sleep 5s

# The Wankel study, in sextants: orbit with a key, then Q returns.
Type "show"
Sleep 800ms
Enter
Wait+Screen@120s /pane size/
Sleep 3500ms
Type "d"
Sleep 3s
Type "q"
Wait+Line /^rash> *$/
Sleep 1200ms

Type "exit"
Sleep 500ms
Enter
Sleep 1s

# Azazel says the job succeeded, and where the picture is.
Type "jobstatus"
Sleep 800ms
Enter
Wait+Line@240s /^tour\$ *$/
Sleep 4s

Hide
Type@2ms 'cp "$(grep -h "^wrote" "$SLAYER_QUEUE"/*.log | grep -F "$TOUR_RENDERS" | grep rash.png | tail -1 | cut -d" " -f2-)" "$TOUR/media/13-rash-machines.png"'
Enter
Sleep 400ms
Type@2ms 'tour_clean'
Enter
Sleep 400ms
