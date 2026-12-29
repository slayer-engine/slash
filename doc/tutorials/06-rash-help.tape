# 06-rash-help.tape: finding your way in a refine session, with no model:
# help, the question mark, a read of the scene, the prompt word, a "how
# could I" question that answers with a readout and changes nothing, and
# the plain theme against the default colours. Nothing is drawn.
# Recorded with vhs (github.com/charmbracelet/vhs).
#
# Run it from the clone root, with slash and slayer built in the tour:
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/06-rash-help.tape
#
# It writes doc/tutorials/media/06-rash-help.gif. The scene beside this
# file, gearbox.set.yaml, is a copy of slash's own planetary gearbox
# fixture (testdata/planetary-gearbox.yaml).

Output doc/tutorials/media/06-rash-help.gif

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

# Open a scene file. refine works on a copy; no model is needed to read.
Type 'slash refine $TOUR/gearbox.set.yaml'
Sleep 500ms
Enter
Wait+Line /rash> *$/
Sleep 1500ms

# The list of everything the prompt understands.
Type "help"
Sleep 800ms
Enter
Wait+Screen /Queue the final image/
Sleep 6s

# The question mark is the same page.
Ctrl+L
Type "?"
Sleep 800ms
Enter
Sleep 4s

# A read of the scene, and the request that started it.
Ctrl+L
Type "what's in the scene?"
Sleep 800ms
Enter
Wait+Screen /Cameras \(2\)/
Sleep 2500ms
Type "prompt"
Sleep 800ms
Enter
Wait+Screen /no recorded sketch prompt/
Sleep 3s

# A "how could I" question gets a readout and no edit.
Type "how could I make the gearbox read better?"
Sleep 800ms
Enter
Wait+Screen /what you/
Sleep 4s

Type "exit"
Sleep 500ms
Enter
Sleep 1s

# The same read with the plain theme: the words are the same, the colours
# are not.
Ctrl+L
Type 'slash refine --theme plain $TOUR/gearbox.set.yaml'
Sleep 500ms
Enter
Wait+Line /rash> *$/
Sleep 1s
Type "what's in the scene?"
Sleep 800ms
Enter
Sleep 4s
Type "exit"
Sleep 500ms
Enter
Sleep 1s

Hide
Type@2ms 'tour_clean'
Enter
Sleep 400ms
