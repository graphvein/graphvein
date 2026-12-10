import type { Props } from './types';
import { type Theme, render } from './ui';

export function Banner(props: Props) {
  const theme: Theme = pick(props.mode);
  return <div className={theme.name} onClick={() => log('click')}>{format(props.title)}</div>;
}

render(<Banner mode="dark" title="x" />);
