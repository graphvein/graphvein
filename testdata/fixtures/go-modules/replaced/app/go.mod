module example.test/replaced/app

go 1.27

require example.test/replaced/lib v0.1.0

replace example.test/replaced/lib => ../lib
