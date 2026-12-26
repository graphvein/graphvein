package secretclass

import "testing"

// Each text is a form of the review: a credential that is no plain part of
// one literal.
func TestMaskExpressions(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`'https://h.example/m?'+new URLSearchParams({token:'planted'})`, `'https://h.example/m?'+new URLSearchParams({token:'{redacted}'})`},
		{"`https://h.example/m?${new URLSearchParams({token:'planted'})}`", "`https://h.example/m?${new URLSearchParams({token:'{redacted}'})}`"},
		{`'/n?token='+encodeURIComponent('planted')`, `'/n?token='+encodeURIComponent('{redacted}')`},
		{`'/n?token='+('planted')+'&page=1'`, `'/n?token='+('{redacted}')+'&page=1'`},
		{`'/n?token='+(process.env.TOK||'planted')`, `'/n?token='+(process.env.TOK||'{redacted}')`},
		{"`/n?token=${process.env.TOK||'planted'}`", "`/n?token=${process.env.TOK||'{redacted}'}`"},
		{"`/n?token=${id?'planted':other}`", "`/n?token=${id?'{redacted}':other}`"},
		{`'/j?token='.concat('planted')`, `'/j?token='.concat('{redacted}')`},
		{`'https://svc:'.concat('planted','@h.example/i')`, `'https://svc:'.concat('{redacted}','@h.example/i')`},
		{`['https://svc:','planted','@h.example/h'].join('')`, `['https://svc:','{redacted}','@h.example/h'].join('')`},
		{`buildUrl('/x',{token:'planted'})`, `buildUrl('/x',{token:'{redacted}'})`},
		{`'/l?'+'token'+'='+'planted'`, `'/l?'+'token'+'='+'{redacted}'`},
		{`'https:\/\/svc:planted@h.example/d'`, `'https:\/\/svc:{redacted}@h.example/d'`},
		{`"/i?token=" + os.environ.get("X", "planted")`, `"/i?token=" + os.environ.get("X", "{redacted}")`},
		{`"/j?token=" + str("planted")`, `"/j?token=" + str("{redacted}")`},
		{`"/c?token={t}".format(t="planted")`, `"/c?token={t}".format(t="{redacted}")`},
		{`"https://%(u)s:%(p)s@h.example" % {"u": "svc", "p": "planted"}`, `"https://%(u)s:%(p)s@h.example" % {"u": "svc", "p": "{redacted}"}`},
		{`"/e?" + "token=" + "planted"`, `"/e?" + "token=" + "{redacted}"`},
		{`"/e?token=" + string([]byte("planted"))`, `"/e?token=" + string([]byte("{redacted}"))`},
		{`format!("/b?token={t}", t = "planted")`, `format!("/b?token={t}", t = "{redacted}")`},
		{`{"client":{"password":"planted","private_key_id":"abc"}}`, `{"client":{"password":"{redacted}","private_key_id":"abc"}}`},
		{`"{\"password\":\"planted\"}"`, `"{\"password\":\"{redacted}\"}"`},
		{`password <> 'planted'`, `password <> '{redacted}'`},
		{`config["SECRET_KEY"] = "planted"`, `config["SECRET_KEY"] = "{redacted}"`},
		{`"${api.token:planted}"`, `"${api.token:{redacted}}"`},
		{`{signingSecret:()=>'planted',user:()=>'someone'}`, `{signingSecret:()=>'{redacted}',user:()=>'someone'}`},
		{`"/a?token="+url.QueryEscape("planted")`, `"/a?token="+url.QueryEscape("{redacted}")`},
		{`'/a?token='+hash('planted')`, `'/a?token='+hash('{redacted}')`},
		{"`/a?token=${hashPassword('planted')}`", "`/a?token=${hashPassword('{redacted}')}`"},
		{`'/a?token='+escapeQuery('planted')`, `'/a?token='+escapeQuery('{redacted}')`},
		{`'/a?token='+encodeParam('planted')`, `'/a?token='+encodeParam('{redacted}')`},
		{`'/a?token='+escape('mysecretplanted')`, `'/a?token='+escape('{redacted}')`},
		{`&url.URL{Scheme:"https",User:url.UserPassword("svc","planted")}`, `&url.URL{Scheme:"https",User:url.UserPassword("svc","{redacted}")}`},
		{`'/a?secret_id=planted&user[pin]=planted&user[auth]=planted'`, `'/a?secret_id={redacted}&user[pin]={redacted}&user[auth]={redacted}'`},
		{`"accesstoken=planted"`, `"accesstoken={redacted}"`},
	} {
		got := MaskURLText(c.in)
		if got != c.want {
			t.Errorf("MaskURLText(%s)\n got %s\nwant %s", c.in, got, c.want)
		}
		if again := MaskURLText(got); again != got {
			t.Errorf("masked twice: %s became %s", got, again)
		}
	}
	for _, same := range []string{
		`'/x?token='+localStorage.getItem('token')`, `'/x?token='+encodeURIComponent(token)`, "`/x?token=${getToken('user')}`", `buildUrl('/x',{page:'1',sort:'name'})`,
		`'/api/token/'+id`, `fetch('/api/auth/login')`, `"/x?key=%s" % name`, `{"token_type": "bearer"}`, `os.environ["TOKEN"] + "/x"`, `t('password')`, `log(ok?'[Auth]tokenread':'[Auth]nothingread')`, `ok?'token_read':'nothing'`, `{headers,credentials:'include',signal}`, "{Authorization:`Basic ${auth}`}", `{onToken:(phase,error)=>log.warn(phase==='prepare'?'one thing':'another')}`,
		`'https://'+host+':8080/x'`, "`https://${host}:${port}/x?api_key=${key}`", `['a','b'].join('/')`, `getServerSideProps("token")`, `url.UserPassword("svc",os.Getenv("PW"))`, `'/x?tokenizer=words&user[name]=a'`, `'/x?token='+req.header('x-access-token')`,
	} {
		if got := MaskURLText(same); got != same {
			t.Errorf("MaskURLText changed ordinary code %s to %s", same, got)
		}
	}
}

func TestMaskCalls(t *testing.T) {
	for in, want := range map[string]string{
		`gin.BasicAuth(gin.Accounts{"admin": "planted"})`:                                            `gin.BasicAuth(gin.Accounts{"admin": "{redacted}"})`,
		`basicAuth({users:{admin:'planted'}})`:                                                       `basicAuth({users:{admin:'{redacted}'}})`,
		`auth({secret:'planted',issuer:'https://i.example',audience:'api',tokenSigningAlg:'HS256'})`: `auth({secret:'{redacted}',issuer:'https://i.example',audience:'api',tokenSigningAlg:'HS256'})`,
		`gin.BasicAuthForRealm(gin.Accounts{"admin":"planted"},"realm")`:                             `gin.BasicAuthForRealm(gin.Accounts{"admin":"{redacted}"},"realm")`,
		`BasicAuth("realm","planted")`:                                                               `BasicAuth("realm","{redacted}")`,
		`requireToken('supersecretplanted')`:                                                         `requireToken('{redacted}')`,
		`requireApiKey('password1234planted')`:                                                       `requireApiKey('{redacted}')`,
		`basicAuth('svc:planted')`:                                                                   `basicAuth('{redacted}')`,
		`requireAuth('svc:planted')`:                                                                 `requireAuth('{redacted}')`,
		`requireToken('abc.def')`:                                                                    `requireToken('{redacted}')`,
		`requireToken(['planted','plantedtwo'])`:                                                     `requireToken(['{redacted}','{redacted}'])`,
		`cookieParser('planted')`:                                                                    `cookieParser('{redacted}')`,
		`auth.basic({svc:'planted'})`:                                                                `auth.basic({svc:'{redacted}'})`,
		`ValidateRequestHeaderLayer::bearer("planted")`:                                              `ValidateRequestHeaderLayer::bearer("{redacted}")`,
		`middleware.KeyAuth(func(k string) bool { return k == "planted" })`:                          `middleware.KeyAuth(func(k string) bool { return k == "{redacted}" })`,
		`KeyAuth(func(kstring)bool{returnk=="planted"})`:                                             `KeyAuth(func(kstring)bool{returnk=="{redacted}"})`,
		`verifyToken((t)=>t==='planted')`:                                                            `verifyToken((t)=>t==='{redacted}')`,
		`requireToken('planted')`:                                                                    `requireToken('{redacted}')`,
		`jwt({secret:'planted',algorithms:['HS256']})`:                                               `jwt({secret:'{redacted}',algorithms:['HS256']})`,
	} {
		if got := MaskCalls(in); got != want {
			t.Errorf("MaskCalls(%s) = %s, want %s", in, got, want)
		}
	}
	for _, same := range []string{
		`passport.authenticate('jwt',{session:false})`, `authorize('admin','editor')`, `requireAuth({role:'admin'})`, `isAuthenticated([P.A],{type:'or'})`,
		`requireApiKey('X-Api-Key')`, `cacheKey('users')`, `withToken(async(req,res)=>{log.warn(phase==='prepare'?'a b':'c d');res.json({code:'gone'})})`, `verifyToken(function(req){return 'x-y'},{type:'or'})`, `checkPermission('users.read')`, `requireAuth('users:read')`, `requireAuth('items.create')`, `requireToken('access_token')`, `verifyToken((req)=>req.method==='GET')`,
	} {
		if got := MaskCalls(same); got != same {
			t.Errorf("MaskCalls changed %s to %s", same, got)
		}
	}
}

func TestSecretParameter(t *testing.T) {
	for _, name := range []string{"accesstoken", "authtoken", "clientsecret", "secretkey", "auth", "authorization", "jwt", "sessionid", "session_id", "sid", "passcode", "password1", "userpassword",
		"subscription-key", "appKey", "licensekey", "hmac", "X-Amz-Signature", "auth[token]", "q%5Btoken%5D", "tokens[]", "api_key", "key", "sig", "otp", "pin", "db-pass", "X-Api-Key", "secret_id", "user[pin]", "user[auth]", "tokenizer_secret"} {
		if !SecretParameter(name) {
			t.Errorf("%s is no secret name", name)
		}
	}
	for _, name := range []string{"token_type", "csrf_token_name", "password_reset", "tokenCount", "secret_expires", "page", "sort_key", "monkey", "author", "signed", "side", "keyword", "design", "tokenizer", "tokenize", "SecretId", "user[name]"} {
		if SecretParameter(name) {
			t.Errorf("%s is a secret name", name)
		}
	}
}
