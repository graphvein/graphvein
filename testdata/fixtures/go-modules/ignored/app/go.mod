module example.test/ignored/app

go 1.27

require example.test/ignored/mid v0.1.0

require example.test/ignored/lib v0.1.0

replace example.test/ignored/mid => ../mid
