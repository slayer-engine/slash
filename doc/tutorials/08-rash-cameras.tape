# 08-rash-cameras.tape: the planetary gearbox's cameras in rash. List the
# authored cameras, move to one and accept it, try another and discard it,
# then slide the camera sideways in words. No model runs; every picture is
# drawn by the tour's private Azazel queue. Recorded with vhs
# (github.com/charmbracelet/vhs).
#
# Run it from the clone root, with slash and slayer built in the tour and
# an Azazel worker running on the tour's queue (see README.md):
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/08-rash-cameras.tape
#
# It writes doc/tutorials/media/08-rash-cameras.gif and, from the same
# run, the accepted camera's picture as media/08-rash-cameras.png.

Output doc/tutorials/media/08-rash-cameras.gif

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

# Open rash on the stock gearbox.
Type "slash rash planetary gearbox"
Sleep 500ms
Enter
Wait+Line /rash> *$/
Sleep 2s

# The authored cameras. One is current.
Type "cameras"
Sleep 800ms
Enter
Wait+Screen /Authored cameras/
Sleep 2s

# Propose the other one. The draw is queued; give it a few seconds to
# finish, then keep the camera.
Type "camera exploded"
Sleep 800ms
Enter
Wait+Screen /Review the preview/
Sleep 7s
Type "accept"
Sleep 800ms
Enter
Wait+Screen /Applied sketch as turn 1/
Sleep 1500ms
Type "status"
Sleep 800ms
Enter
Sleep 1s
Sleep 2500ms

# Try the first camera again, and drop it.
Type "camera cutaway"
Sleep 800ms
Enter
Sleep 1s
Sleep 6s
Type "discard"
Sleep 800ms
Enter
Sleep 1s
Sleep 2s

# Slide the camera in words; accept the slid position.
Type "move the camera 0.1 m to the left"
Sleep 800ms
Enter
Sleep 1s
Sleep 7s
Type "accept"
Sleep 800ms
Enter
Sleep 1s
Sleep 2500ms

Type "exit"
Sleep 500ms
Enter
Sleep 1s

# Keep the accepted camera's picture for the page, then tidy up.
Hide
Type@2ms 'until ls "$TOUR_RENDERS"/frames/*/preview-*/camera-slide-*.png >/dev/null 2>&1; do sleep 1; done; sleep 2; cp "$(ls -t "$TOUR_RENDERS"/frames/*/preview-*/camera-slide-*.png | head -1)" "$TOUR/media/08-rash-cameras.png"; tour_clean'
Enter
Sleep 4s
