# Diagnostics and themes in slash

The pre-flight builtin prepends the pre-flight verb to the arguments
and uses the same checkout-local handoff as slayer. The child owns the
checks, output and exit status. Test-slay is available through the
existing slayer command.

Puzzlemouth reads the shell's theme flag. The plain theme is the default.
The light and dark Charmtone themes style the directory notice, primary
prompt and continuation prompt. Each theme pairs a foreground and
background.

The terminal's supported colour profile determines the
available palette. Scripts, dry runs and terminals with colour disabled
use plain text. Child command streams go directly to the same writers
they use today.

The dark theme uses Ice on BBQ. The light theme uses BBQ on Sash. For
256-colour terminals, use the neutral grey ramp for BBQ. The automatic
conversion maps BBQ to dark blue and raises both themes above the
contrast ceiling.
