module.exports = { async rewrites() { return [{ source: '/api/:path*', destination: 'https://svc:{{P:next-rewrite}}@api.example.net/:path*?token={{P:next-rewrite-query}}' }] } }
