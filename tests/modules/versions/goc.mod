module example.com/app

// The app asks for geom v1.1.0, util for v1.2.0: the build uses v1.2.0,
// the highest any requirement names (minimal version selection).
require (
	example.com/geom v1.1.0
	example.com/util v1.0.0
)
