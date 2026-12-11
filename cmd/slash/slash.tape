# slash.tape: a short walk through slash and its taxa view, recorded with
# vhs (github.com/charmbracelet/vhs).
#
# Run it from the checkout root, with slash built:
#
#   go -C slash build -o ../bin/slash ./cmd/slash
#   vhs slash/cmd/slash/slash.tape
#
# It writes slash/cmd/slash/slash.gif. Nothing is drawn and no model runs: the
# taxa view reads the manufactory's own list of what it makes.
#
# The ground is #1d1430, the dark ground slash's colours are tested
# against for contrast (roles_test.go).

Output slash/cmd/slash/slash.gif

Set Shell "bash"
Set FontSize 16
Set Width 1600
Set Height 900
Set Padding 24
Set TypingSpeed 45ms
Set Theme { "name": "slash-dark", "background": "#1d1430", "foreground": "#f5f2ea", "selection": "#3a2d5c", "cursor": "#f5f2ea", "black": "#1d1430", "red": "#ff6e63", "green": "#00e3a0", "yellow": "#f5c85a", "blue": "#6b8cff", "magenta": "#c77dff", "cyan": "#4fd6e8", "white": "#d8d2e6", "brightBlack": "#6a5f86", "brightRed": "#ff8a80", "brightGreen": "#5ff0bd", "brightYellow": "#ffd97a", "brightBlue": "#8fa8ff", "brightMagenta": "#d9a1ff", "brightCyan": "#7fe4f0", "brightWhite": "#f5f2ea" }

Hide
Type "unset TMUX; clear" Enter
Show

# The shell opens at the checkout root and says what the package there is.
Type "bin/slash" Sleep 300ms Enter
Sleep 3s

# The taxa view: the manufactory's animals and plants as folders, its
# constructors as items. Tab completes a taxon.
Type "taxa" Sleep 300ms Enter
Sleep 2s
Type "ls" Sleep 300ms Enter
Sleep 2.5s
Type "cd vert" Sleep 300ms Tab Sleep 600ms Enter
Sleep 2s
Type "ls" Sleep 300ms Enter
Sleep 2.5s
Type "cd mammals/whales" Sleep 300ms Enter
Sleep 2s
Type "ls" Sleep 300ms Enter
Sleep 2s

# A constructor says what it takes.
Type "./orca --help" Sleep 300ms Enter
Sleep 5s
Ctrl+L
Sleep 500ms

# A bare cd goes to the top of the view. Each folder says what it holds.
Type "cd" Sleep 300ms Enter
Sleep 1.5s
Type "cd molluscs/squid" Sleep 300ms Enter
Sleep 4s
Type "ls" Sleep 300ms Enter
Sleep 2.5s

# cd .. from the top of the view leaves it.
Type "cd" Sleep 300ms Enter
Sleep 1s
Type "cd .." Sleep 300ms Enter
Sleep 1.5s
Ctrl+L
Sleep 500ms

# The same what-if as a one-shot: the set that would place a spy-hopping
# orca, and what the kind makes. Nothing is drawn; the set is the output,
# ready for slayer.
Type "taxa orca --pose spy-hop" Sleep 300ms Enter
Sleep 7s

# End of input leaves slash.
Ctrl+D
Sleep 1s
