module example.test/partial/one

go 1.27

require example.test/partial/mid v0.1.0

require example.test/partial/lib v0.1.0

replace example.test/partial/mid => ../mid

replace example.test/partial/lib => ../lib
