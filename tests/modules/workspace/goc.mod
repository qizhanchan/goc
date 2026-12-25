module example.com/app

// lib is in no cache and tool is not required: both are in goc.work.
require example.com/lib v0.1.0

replace example.com/lib => ./nowhere
