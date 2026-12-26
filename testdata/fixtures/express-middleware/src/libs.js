// SH-E38: one route per entry of the library table. Each handler answers
// without a status, so its 200 and its content type are claimed only when
// the library leaves the response as written.
const express = require('express');
const expressPino = require('express-pino-logger');
const pinoHttp = require('pino-http');
const { pinoHttp: namedPino } = require('pino-http');
const expressWinston = require('express-winston');
const winston = require('winston');
const responseTime = require('response-time');
const requestID = require('express-request-id').default;
const rTracer = require('cls-rtracer');
const httpContext = require('express-http-context');
const promBundle = require('express-prom-bundle');
const session = require('express-session');
const cookieSession = require('cookie-session');
const flash = require('connect-flash');
const passport = require('passport');
const { expressjwt } = require('express-jwt');
const { auth: bearer } = require('express-oauth2-jwt-bearer');
const basicAuth = require('express-basic-auth');
const rateLimit = require('express-rate-limit');
const { rateLimit: namedLimit } = require('express-rate-limit');
const slowDown = require('express-slow-down');
const { slowDown: namedSlow } = require('express-slow-down');
const timeout = require('connect-timeout');
const csrf = require('csurf');
const hpp = require('hpp');
const mongoSanitize = require('express-mongo-sanitize');
const multer = require('multer');
const nocache = require('nocache');
const requestIp = require('request-ip');
const useragent = require('express-useragent');
const serveStatic = require('serve-static');
const favicon = require('serve-favicon');
const methodOverride = require('method-override');
const cors = require('cors');
const helmet = require('helmet');
const morgan = require('morgan');
const compression = require('compression');

const libs = express.Router();
const silent = { level: 'silent' };
const transports = [new winston.transports.Console({ silent: true })];
const ok = (req, res) => {
  res.json({ ok: true });
};

// The strategy of the fixture: a "user" header lets the request in.
class HeaderStrategy {
  constructor() {
    this.name = 'header';
  }
  authenticate(req) {
    if (req.headers['x-user']) return this.success({ name: req.headers['x-user'] });
    return this.fail('Header');
  }
}
passport.use(new HeaderStrategy());

libs.get('/express-pino-logger', expressPino(silent), ok);
libs.get('/pino-http', pinoHttp(silent), ok);
libs.get('/pino-http-named', namedPino({ level: 'silent', genReqId: (req, res) => { res.setHeader('X-Id', '1'); return '1'; } }), ok);
libs.get('/express-winston', expressWinston.logger({ transports }), ok);
libs.get('/express-winston-error', expressWinston.errorLogger({ transports }), ok);
libs.get('/response-time', responseTime(), ok);
libs.get('/response-time-digits', responseTime({ digits: 1 }), ok);
libs.get('/express-request-id', requestID(), ok);
libs.get('/cls-rtracer', rTracer.expressMiddleware({ echoHeader: true }), ok);
libs.get('/express-http-context', httpContext.middleware, ok);
libs.get('/express-prom-bundle', promBundle({ includeMethod: true }), ok);
libs.get('/express-session', session({ secret: 's', resave: false, saveUninitialized: true }), ok);
libs.get('/cookie-session', cookieSession({ keys: ['k'] }), ok);
libs.get('/connect-flash', flash(), ok);
libs.get('/passport-initialize', passport.initialize(), ok);
libs.get('/passport-session', session({ secret: 's', resave: false, saveUninitialized: true }), passport.session(), ok);
libs.get('/passport-authenticate', passport.authenticate('header', { session: false }), ok);
const SECRET = 'a-secret-of-the-fixture-32-bytes-long';
libs.get('/express-jwt', expressjwt({ secret: SECRET, algorithms: ['HS256'] }), ok);
libs.get('/express-oauth2-jwt-bearer', bearer({ secret: SECRET, issuer: 'https://issuer.test/', audience: 'fixture', tokenSigningAlg: 'HS256' }), ok);
libs.get('/express-basic-auth', basicAuth({ users: { ada: 'pw' } }), ok);
const limiter = rateLimit({ windowMs: 60000, limit: 1, validate: false });
libs.get('/express-rate-limit', limiter, ok);
libs.get('/express-rate-limit-status', namedLimit({ windowMs: 60000, limit: 1, statusCode: 420, validate: false }), ok);
libs.get('/express-slow-down', slowDown({ windowMs: 60000, delayAfter: 1, delayMs: () => 1, validate: false }), ok);
libs.get('/express-slow-down-named', namedSlow({ windowMs: 60000, delayAfter: 1, delayMs: () => 1, validate: false }), ok);
libs.get('/connect-timeout', timeout('5s'), ok);
libs.get('/csurf', csrf({ cookie: true }), ok);
libs.get('/hpp', hpp(), ok);
libs.get('/express-mongo-sanitize', mongoSanitize(), ok);
const upload = multer({ storage: multer.memoryStorage() });
libs.post('/multer-single', upload.single('file'), ok);
libs.post('/multer-array', upload.array('files', 2), ok);
libs.post('/multer-fields', upload.fields([{ name: 'a' }]), ok);
libs.post('/multer-none', upload.none(), ok);
libs.post('/multer-any', upload.any(), ok);
libs.get('/nocache', nocache(), ok);
libs.get('/request-ip', requestIp.mw(), ok);
libs.get('/express-useragent', useragent.express(), ok);
libs.get('/express-static', express.static(__dirname), ok);
libs.get('/serve-static', serveStatic(__dirname), ok);
libs.get('/serve-favicon', favicon(Buffer.from('icon')), ok);
libs.get('/cors', cors(), ok);
libs.get('/helmet', helmet(), ok);
libs.get('/morgan', morgan('tiny', { skip: () => true }), ok);
libs.get('/compression', compression(), ok);

// Refused: the option changes what the entry says.
libs.get('/rate-limit-handler', rateLimit({ windowMs: 60000, limit: 1, validate: false, handler: (req, res, next) => { res.status(202); next(); } }), ok);
libs.get('/rate-limit-skip', rateLimit({ windowMs: 60000, limit: 9, validate: false, skip: (req, res) => { res.status(203); return true; } }), ok);
libs.get('/pino-http-status', pinoHttp({ level: 'silent', customProps: (req, res) => { if (!res.headersSent) res.type('text/plain'); return {}; } }), ok);
libs.get('/response-time-callback', responseTime((req, res) => { res.statusCode = 299; }), ok);
libs.get('/method-override', methodOverride('X-HTTP-Method'), ok);
// Paths a library answers itself.
libs.get('/favicon.ico', favicon(Buffer.from('icon')), ok);
// A library the table does not list.
libs.get('/unlisted', require('express-unlisted')(), ok);

// The library called inside a repository middleware.
const byHeader = (req, res, next) => {
  passport.authenticate('header', { session: false })(req, res, next);
};
libs.get('/passport-inside', byHeader, ok);
const optional = (req, res, next) => {
  passport.authenticate('header', { session: false }, (err, user) => {
    if (err) return next(err);
    if (user) req.user = user;
    next();
  })(req, res, next);
};
libs.get('/passport-optional', optional, ok);

module.exports = libs;
