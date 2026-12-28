export function Login({ demo }: { demo: boolean }) {
  // Trap: a password in one branch of a condition.
  const values = { email: '', password: demo ? 'planted-demo-1' : '' };
  return <Form values={values} render={(token) => <Input type="password" name="password" label="Password" />} />;
}
