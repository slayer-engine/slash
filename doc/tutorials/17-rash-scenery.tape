# 17-rash-scenery.tape: scenery mode. One sentence, "a fictional power
# station with two cooling towers", and a local model writes a whole
# scene. The checker refuses a draft that breaks a rule and says why, the
# model tries again, and the next draft is accepted. rash queues the
# picture through the tour's private Azazel queue, shows the scene in
# sextants, and the queue's own line says the draw succeeded. The model
# runs for real; the seconds spent waiting for it are cut from the
# recording.
# Recorded with vhs (github.com/charmbracelet/vhs).
#
# Run it from the clone root, with slash and slayer built in the tour, an
# Azazel worker on the tour's queue and the local model server up (see
# README.md):
#
#   SLAYER_TOUR=/srv/slayer-tour/slayer TOUR="$PWD/doc/tutorials" PATH="/srv/slayer-tour/bin:$PATH" vhs doc/tutorials/17-rash-scenery.tape
#
# It writes doc/tutorials/media/17-rash-scenery.gif and, from the same
# run, the picture the draw made as media/17-rash-scenery.png. The job
# number is not known until the draw is queued, so the hidden step after
# the session sets job to it.

Output doc/tutorials/media/17-rash-scenery.gif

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
Type@2ms 'source "$TOUR/tour-env.sh"; tour_model; clear'
Enter
Sleep 800ms
Show

# The brief, in words.
Type 'slash rash "a fictional power station with two cooling towers"'
Sleep 500ms
Enter

# The wait for the model is not recorded.
Hide
Wait+Screen@10m /Working set|exit status/
Show
Sleep 8s

# The scene the model wrote, in sextants.
Type "show"
Sleep 800ms
Enter
Sleep 6s
Type "q"
Sleep 800ms
Enter
Sleep 1s
Type "exit"
Sleep 500ms
Enter
Sleep 800ms

# Hidden: find the draw's job number and wait for the draw to finish.
Hide
Type@2ms 'job=$("$SLAYER_AZAZEL_BIN" status --queue "$TOURROOT/queue" | jq -r --arg d "$TOUR_RENDERS/" "[.jobs[] | select(.request.args | join(\" \") | contains(\$d + \"frames/\"))] | last | .sequence"); until slash render-status $job | grep -q succeeded; do sleep 1; done; clear; echo drawn'
Enter
Wait+Screen@10m /^drawn/
Type@2ms 'clear'
Enter
Sleep 600ms
Show

Type 'slash render-status $job'
Sleep 800ms
Enter
Wait+Screen@30s /succeeded/
Sleep 4s

# Keep the picture for the page, then tidy up.
Hide
Type@2ms 'cp "$(slash render-status $job | sed -n "s/^Picture //p")" "$TOUR/media/17-rash-scenery.png"; tour_clean'
Enter
Sleep 2s
