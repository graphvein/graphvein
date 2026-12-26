module example.test/suffix/app

go 1.27

require example.test/suffix/lib/v2 v2.0.0

replace example.test/suffix/lib/v2 => ../second
