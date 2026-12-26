module example.test/versions/app

go 1.27

require example.test/versions/lib v0.1.0

replace (
	example.test/versions/lib => ../lib
	example.test/versions/lib v0.1.0 => ../fork
)
