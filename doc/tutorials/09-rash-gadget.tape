# 09-rash-gadget.tape: the gearbox as a gadget, a set of named parts with
# authored views. Ask what it has, show the exploded view, isolate one part,
# then go back to the assembled view. No model runs; every picture is drawn
# by the tour's private Azazel queue. Recorded with vhs
# (github.com/charmbracelet/vhs).
#
# Run it from the clone root, with slash and slayer built in the tour and
# an Azazel worker running on the tour's queue (see README.md):
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/09-rash-gadget.tape
#
# It writes doc/tutorials/media/09-rash-gadget.gif and, from the same run,
# the exploded view's picture as media/09-rash-gadget.png.

Output doc/tutorials/media/09-rash-gadget.gif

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
Sleep 2s

# What gadgets the set holds, and what views the gearbox has.
Type "list gadgets"
Sleep 800ms
Enter
Wait+Screen /Gadget assemblies/
Sleep 2s
Type "What views does reduction have?"
Sleep 800ms
Enter
Wait+Screen /Authored views/
Sleep 2500ms

# Its parts: thirty names. The screen scrolls to the end of the list.
Type "what parts does reduction have?"
Sleep 800ms
Enter
Sleep 2s
Sleep 3s

# The exploded view. The draw is queued; wait a few seconds, then keep it.
Type "show reduction exploded"
Sleep 800ms
Enter
Sleep 1s
Sleep 7s
Type "accept"
Sleep 800ms
Enter
Sleep 1s
Sleep 2s

# One part by itself.
Type "show only sun gear"
Sleep 800ms
Enter
Sleep 1s
Sleep 7s
Type "accept"
Sleep 800ms
Enter
Sleep 1s
Sleep 2s

# And back.
Type "return to the assembled view"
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

# Keep the exploded view's picture for the page, then tidy up.
Hide
Type@2ms 'until ls "$TOUR_RENDERS"/frames/*/preview-*/gadget-view-1.png >/dev/null 2>&1; do sleep 1; done; sleep 2; cp "$(ls "$TOUR_RENDERS"/frames/*/preview-*/gadget-view-1.png | head -1)" "$TOUR/media/09-rash-gadget.png"; tour_clean'
Enter
Sleep 4s
