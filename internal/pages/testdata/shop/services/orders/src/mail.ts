/* Sends mail through the provider's HTTP API. */
export function sendMail(id: string) {
  return fetch('https://api.sendgrid.com/v3/mail/send', { method: 'POST', body: id });
}
