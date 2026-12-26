module example.test/longer/app

go 1.27

require example.test/longer/lib v0.1.0

require example.test/longer/lib/sub v0.1.0

replace example.test/longer/lib => ../lib
