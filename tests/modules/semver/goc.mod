module "example.com/app" // a path may be quoted

goc 0.1

// pseudo needs pre v1.0.0-rc.10, which is above rc.2; the later
// pseudo-version is above the earlier one.
require (
	example.com/pre v1.0.0-rc.2
	example.com/pseudo v0.0.0-20261224120000-ffffff123456
	example.com/pseudo v0.0.0-20261225120000-abcdef123456 // indirect
	example.com/Acme/Kit v1.0.0-RC1
)

// Two major versions are two modules.
require example.com/big v1.5.0+meta.1
require example.com/big/v2 v2.1.0
