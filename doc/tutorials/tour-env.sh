# tour-env.sh: what every tutorial tape's hidden setup sources, in bash.
#
# SLAYER_TOUR is a clean slayer checkout with bin/slayer built; its parent
# folder, TOURROOT, also holds bin/azazel and an Azazel queue with one worker
# running on it (see README.md, "Re-record the GIFs"). Nothing here reads or
# writes anything of the person recording: slayer's settings are switched
# off, and every draw, cache and session folder is a scratch folder under
# TOURROOT that tour_clean removes when a tape ends.

unset TMUX PROMPT_COMMAND
export PS1="tour$ " SLAYER_CONFIG=/dev/null
TOURROOT="$(dirname "$SLAYER_TOUR")"
export SLAYER_QUEUE="$TOURROOT/queue" SLAYER_AZAZEL_BIN="$TOURROOT/bin/azazel"
TOUR_RENDERS="$(mktemp -d "$TOURROOT/tour.XXXXXX")"
export SLAYER_RENDERS="$TOUR_RENDERS" SLAYER_CACHE="$TOUR_RENDERS/cache"
mkdir -p "$SLAYER_CACHE"
cd "$SLAYER_TOUR" || return

# tour_model points slayer's settings at the tour's local model: it writes
# a settings file in this tape's scratch folder that names tour-crush.json
# (beside the tapes, found through TOUR), and switches SLAYER_CONFIG to it.
tour_model() {
	printf 'rash-crush-config %s\n' "$TOUR/tour-crush.json" >"$TOUR_RENDERS/slayer.config"
	export SLAYER_CONFIG="$TOUR_RENDERS/slayer.config"
}

# tour_clean removes this tape's scratch folder, and only a folder this file
# made: a name of the exact shape mktemp gave it, directly under TOURROOT.
tour_clean() {
	case "$TOUR_RENDERS" in
	"$TOURROOT"/tour.??????) find "$TOUR_RENDERS" -depth -delete ;;
	esac
}
