module example.test/renamed/app

go 1.27

require example.test/renamed/lib v0.1.0

replace example.test/renamed/lib => ../fork
