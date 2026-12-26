module example.test/replaced/chain

go 1.27

require example.test/replaced/mid v0.1.0

require example.test/replaced/lib v0.1.0

replace example.test/replaced/mid => ../mid

replace example.test/replaced/lib => ../lib
