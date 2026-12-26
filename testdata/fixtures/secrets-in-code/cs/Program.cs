using System.Net.Http;

namespace Shop
{
    public class Client
    {
        const string Token = "{{P:cs-const-token}}";
        public void Get()
        {
            new HttpClient().GetAsync("https://svc:{{P:cs-user}}@api.example.net/api/items?token={{P:cs-query}}");
        }
        public void Pull(string password = "{{P:cs-param-default}}") { }
    }
}
