module example.com/app

require example.com/geom v1.1.0

// Work on geom beside the app: the directory is used instead of the cache.
replace example.com/geom => ./localgeom
