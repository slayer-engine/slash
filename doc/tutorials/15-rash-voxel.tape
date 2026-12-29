# 15-rash-voxel.tape: edit a voxel grid that already exists, in slash
# refine, with no model: read the scene, turn a grid, resize it, undo, and
# see the sentence refine prints when an edit is misspelt. The draw that
# refine queues is then followed to success and shown. Recorded with vhs
# (github.com/charmbracelet/vhs).
#
# Run it from the root of this repository, with slash and slayer built in
# the tour:
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/15-rash-voxel.tape
#
# It writes doc/tutorials/media/15-rash-voxel.gif and, from a hidden
# command in the same run, the picture of the finished draw as
# doc/tutorials/media/15-rash-voxel.png. The set is the sea stack study
# from the slayer checkout, copied with its assets into a scratch folder
# under the renders folder, and lit by two lamps (sea-stack-lamps.sed)
# because its own sun needs source data the tour does not carry. Nothing is
# written in the repository except the two media files.
#
# The ground is #1d1430, the dark ground slash's colours are tested
# against for contrast (roles_test.go).

Output doc/tutorials/media/15-rash-voxel.gif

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
Type@2ms 'source "$TOUR/tour-env.sh"; export W="$SLAYER_RENDERS/work"; mkdir -p "$W"; cp -R "$SLAYER_TOUR/testdata/distillery/assets" "$W/assets"; clear'
Enter
Sleep 800ms
Show

# A copy of the study, lit by lamps. The voxel grids are as authored.
Type 'sed -f $TOUR/sea-stack-lamps.sed $SLAYER_TOUR/testdata/distillery/sea-stack-study.yaml > $W/stack.yaml' Sleep 300ms Enter
Sleep 1s
Type 'slash refine $W/stack.yaml' Sleep 500ms Enter
Wait+Line /rash> *$/
Sleep 1s

# Reading the scene calls no model and draws nothing.
Type "what's in the scene?" Sleep 500ms Enter
Wait+Screen /Voxel grids/
Sleep 3s
Type "describe the voxel grids" Sleep 500ms Enter
Wait+Screen /spire +56 east/
Sleep 4s
Ctrl+L
Sleep 400ms

# A typed edit: it is applied at once, checked, and drawn.
Type "Turn the voxel grid stack to 45 degrees clockwise" Sleep 500ms Enter
Wait+Screen@30s /Azazel job/
Sleep 4s
Type "keep" Sleep 500ms Enter
Sleep 2500ms
Ctrl+L
Sleep 400ms

Type "Resize the voxel grid stack to 0.25 metres per cube" Sleep 500ms Enter
Wait+Screen@30s /Azazel job/
Sleep 4s
Type "undo" Sleep 500ms Enter
Wait+Screen@30s /undid turn/
Sleep 3s
Ctrl+L
Sleep 400ms

# A misspelt edit says what it needs, with an example.
Type "Turn the voxel grid" Sleep 500ms Enter
Wait+Screen /For example/
Sleep 5s

Type "exit" Sleep 500ms Enter
Sleep 1s
Ctrl+L

# The draw refine queued after the undo: follow it to success.
Hide
Type@2ms 'export JOB=$(basename "$(grep -l "$SLAYER_RENDERS" "$SLAYER_QUEUE"/*.log | sort | tail -1)" | cut -c1-20 | sed "s/^0*//")'
Enter
Sleep 500ms
Ctrl+L
Sleep 300ms
Show
Type 'slash render-status $JOB' Sleep 400ms Enter
Sleep 5s
Type 'slash render-status $JOB' Sleep 400ms Enter
Sleep 5s
Type 'slash render-status $JOB' Sleep 400ms Enter
Wait+Screen@120s /succeeded/
Sleep 4s
Hide
Type@2ms 'cp "$(slash render-status $JOB | awk "/^Picture/ {print \$2}")" "$TOUR/media/15-rash-voxel.png"'
Enter
Sleep 4s

Hide
Type@2ms "tour_clean"
Enter
Sleep 400ms
