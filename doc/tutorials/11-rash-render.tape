# 11-rash-render.tape: render it. Inside a gearbox session, queue a preview
# and then the final picture through the tour's private Azazel queue; then
# outside the session, ask the queue about the final until it says it
# succeeded, and read the draw time from the job's log. No model runs.
# Recorded with vhs (github.com/charmbracelet/vhs).
#
# Run it from the clone root, with slash and slayer built in the tour and
# an Azazel worker running on the tour's queue (see README.md):
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/11-rash-render.tape
#
# It writes doc/tutorials/media/11-rash-render.gif and, from the same run,
# the final picture as media/11-rash-render.png. The job number is not known
# until the draw is queued, so the hidden step after the session sets job
# to it and log to its log file.

Output doc/tutorials/media/11-rash-render.gif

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

# A small preview first: it is queued, and the line says where the
# picture will be.
Type "queue preview"
Sleep 800ms
Enter
Wait+Screen /show-1.png/
Sleep 2500ms

# Then the final picture, at the size the set's own film gives it.
Type "render it"
Sleep 800ms
Enter
Wait+Screen /final.png/
Sleep 2500ms

Type "exit"
Sleep 500ms
Enter
Sleep 800ms

# Hidden: find the final's job number and its log.
Hide
Type@2ms 'job=$("$SLAYER_AZAZEL_BIN" status --queue "$TOURROOT/queue" | jq -r --arg d "$TOUR_RENDERS/" "[.jobs[] | select(.request.args | join(\" \") | contains(\$d + \"frames/\") and contains(\"slash-final\"))] | last | .sequence"); printf -v log "%s/queue/%020d.0001.log" "$TOURROOT" "$job"; clear'
Enter
Sleep 600ms
Show

# Ask the queue about the final job.
Type 'slash render-status $job'
Sleep 800ms
Enter
Sleep 2500ms

# Hidden: wait for it to finish, if it has not.
Hide
Type@2ms 'until slash render-status $job | grep -q succeeded; do sleep 1; done; clear'
Enter
Sleep 2s
Show

Type 'slash render-status $job'
Sleep 800ms
Enter
Wait+Screen /succeeded/
Sleep 2500ms

# The draw time is in the job's own log.
Type 'tail -n 2 $log'
Sleep 800ms
Enter
Sleep 4s

# Keep the final picture for the page, then tidy up.
Hide
Type@2ms 'cp "$(slash render-status $job | sed -n "s/^Picture //p")" "$TOUR/media/11-rash-render.png"; tour_clean'
Enter
Sleep 2s
