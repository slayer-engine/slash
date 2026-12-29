# orca-light.sed: what 02-taxa.tape adds to the set that taxa prints for
# an orca. That set is the animal alone: no light, a frame of 8 by 8 and
# a camera far off, so a draw of it is black. This puts two lamps in the
# world and brings the camera in. Nothing else changes.
s/world: {unit: 1}/world:\
    unit: 1\
    lamps:\
      key: {at: [-6, -9, 6], temperature: 5600, strength: 400, radius: 0.5, source: eye}\
      fill: {at: [8, -6, 2], temperature: 7300, strength: 150, radius: 0.5, source: eye}/
s/film: {width: 8, height: 8, rays: 1}/film: {width: 320, height: 180, rays: 4}/
s/at: \[0, -20, 2\]/at: [0.4, -11, 0]/
s/look_at: \[0, 0, 2\]/look_at: [0.4, 0, 0]/
