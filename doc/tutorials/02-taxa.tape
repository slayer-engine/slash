# 02-taxa.tape: slash's taxa view, the manufactory's list of what it
# makes, ending in a picture: find an orca, save its set, draw it, and
# browse the rest. Recorded with vhs (github.com/charmbracelet/vhs).
#
# Run it from the root of this repository. SLAYER_TOUR is a clean slayer
# checkout with slash on the PATH, so nothing of the machine it was made on
# shows in the picture:
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/02-taxa.tape
#
# It writes doc/tutorials/media/02-taxa.gif and, from a hidden command in
# the same run, the draw's picture as doc/tutorials/media/02-taxa.png. No
# model runs. The set is saved in a scratch folder under the renders
# folder, never in the repository. The first line of a set, its schema
# address, is never on screen: the set is written to a file, not printed.
#
# The ground is #1d1430, the dark ground slash's colours are tested
# against for contrast (roles_test.go).

Output doc/tutorials/media/02-taxa.gif

Set Shell "bash"
Set FontFamily "Iosevka Term"
Set FontSize 20
Set Width 1280
Set Height 720
Set Padding 22
Set Framerate 12
Set TypingSpeed 35ms
Set Theme { "name": "slash-dark", "background": "#1d1430", "foreground": "#f5f2ea", "selection": "#3a2d5c", "cursor": "#f5f2ea", "black": "#1d1430", "red": "#ff6e63", "green": "#00e3a0", "yellow": "#f5c85a", "blue": "#6b8cff", "magenta": "#c77dff", "cyan": "#4fd6e8", "white": "#d8d2e6", "brightBlack": "#6a5f86", "brightRed": "#ff8a80", "brightGreen": "#5ff0bd", "brightYellow": "#ffd97a", "brightBlue": "#8fa8ff", "brightMagenta": "#d9a1ff", "brightCyan": "#7fe4f0", "brightWhite": "#f5f2ea" }

Hide
Type@2ms 'source "$TOUR/tour-env.sh"; export W="$SLAYER_RENDERS/work"; mkdir -p "$W"; clear'
Enter
Sleep 800ms
Show

Type "slash" Sleep 300ms Enter
Wait+Line /slash .* >/
Sleep 1s

# Find a constructor by name.
Type "taxa search orca" Sleep 300ms Enter
Wait+Screen /whales\/orca/
Sleep 2s

# A constructor says what it takes. Only the first screenful is shown.
Type "taxa orca --help | head -n 8" Sleep 300ms Enter
Wait+Screen /usage/
Sleep 4s
Ctrl+L
Sleep 400ms

# Run it with parameters: the output is a set, saved to a file.
Type 'taxa orca --seed 7 --pose spy-hop > $W/orca.set.yaml' Sleep 300ms Enter
Sleep 1500ms

# The set is the animal alone: no light, a far camera. Two lamps and a
# nearer camera are added (orca-light.sed) so there is something to see.
Type 'sed -f $TOUR/orca-light.sed $W/orca.set.yaml > $W/lit.set.yaml' Sleep 300ms Enter
Sleep 2s
Ctrl+L
Sleep 400ms

# Look at it in sextants. W A S D orbit; q returns.
Type 'preview $W/lit.set.yaml' Sleep 300ms Enter
Sleep 4s
Type "d" Sleep 700ms Type "d" Sleep 700ms Type "d" Sleep 1500ms
Type "q" Sleep 1s
Ctrl+L
Sleep 400ms

# Draw it through Azazel, and ask how the job is doing.
Type 'render $W/lit.set.yaml | tee $SLAYER_RENDERS/receipt' Sleep 300ms Enter
Wait+Screen@60s /Output/
Sleep 3s
Hide
Type@2ms 'export JOB=$(awk "/^Azazel job/ {print \$3; exit}" $SLAYER_RENDERS/receipt)'
Enter
Sleep 500ms
Ctrl+L
Sleep 300ms
Show
Type 'render-status $JOB' Sleep 300ms Enter
Sleep 6s
Type 'render-status $JOB' Sleep 300ms Enter
Sleep 6s
Type 'render-status $JOB' Sleep 300ms Enter
Wait+Screen@120s /succeeded/
Sleep 3s
Hide
Type@2ms 'cp $SLAYER_RENDERS/frames/*/preview.png "$TOUR/media/02-taxa.png"'
Enter
Sleep 500ms
Ctrl+L
Show

# taxa alone browses: animals and plants are folders, constructors items.
Sleep 1s
Type "taxa" Sleep 300ms Enter
Sleep 1500ms
Type "ls" Sleep 300ms Enter
Sleep 2s
Type "cd vert" Sleep 300ms Tab Sleep 400ms
Type "mam" Sleep 300ms Tab Sleep 400ms
Type "wha" Sleep 300ms Tab Sleep 400ms
Enter
Sleep 1s
Type "ls -l" Sleep 300ms Enter
Sleep 2500ms

# A bare cd goes to the top of the view; cd .. from there leaves it.
Type "cd" Sleep 300ms Enter
Sleep 1s
Type "cd .." Sleep 300ms Enter
Sleep 1s
Wait+Line /slash .* >/

Type "exit" Sleep 300ms Enter
Sleep 1s

Hide
Type@2ms "tour_clean"
Enter
Sleep 400ms
