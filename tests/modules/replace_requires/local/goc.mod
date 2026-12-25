module example.com/local

// Not the version chosen (v1.1.0 is), but what util v1.0.0 requires still
// counts: geom v1.2.0. The replace is for working on this module by itself:
// only the main module's replaces apply.
require example.com/util v1.0.0

replace example.com/geom => ./nowhere
