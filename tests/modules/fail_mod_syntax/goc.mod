module example.com/app
requires example.com/geom v1.1.0
exclude (
module example.com/again
module
goc 1
goc 0.1
goc 0.1
replace example.com/a v1.0.0 => ./a
replace example.com/a => example.com/b v1.0.0
replace example.com/a => example.com/b
replace example.com/a => ./a
replace example.com/a => ./b
require example.com/geom
require example.com/geom v1.2
require example.com/geom v1.2.0-01
require example.com/geom v1.2.0+
require example.com/geom latest
replace "example.com/a => ./a
require ( example.com/geom v1.1.0 )
)
require (
	example.com/geom v1.1.0 x
