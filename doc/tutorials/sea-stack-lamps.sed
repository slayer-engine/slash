# sea-stack-lamps.sed: what 15-rash-voxel.tape does to its copy of the
# sea stack study. The study is lit by a measured sun, which needs a shelf
# of source data this tour does not carry, so the copy is lit by two
# lamps instead. The voxel grids and their cameras are untouched.
/^  light: sun/s/sun/none/
/^  air: earth/d
/^  location:/d
/^  date:/d
/^  timeofday:/d
/^  utc-offset:/d
/^  groundless-air:/,/^    boundary:/d
s/^  world:$/  world:\
    lamps:\
      key: {at: [-150, -250, 180], temperature: 5600, strength: 600000, radius: 5, source: eye}\
      fill: {at: [200, -150, 60], temperature: 7300, strength: 150000, radius: 5, source: eye}/
