import {
  Constant, Builder, Guarded, Conditional, Merged, Inside, Block, Through, Member, Closed, Provided, ProvidedMaybe, List, Posted, Changed, Twice, Unknown, Middled, OwnMiddled, Configured, ConfiguredGet, ClosedByName,
} from './hooks';

export function Screen({ id }: { id: string }) {
  return (
    <ul>
      <Constant />
      <Builder id={id} />
      <Guarded id={id} />
      <Conditional id={id} />
      <Merged />
      <Inside />
      <Block />
      <Through />
      <Member />
      <Closed />
      <Provided />
      <ProvidedMaybe id={id} />
      <List id={id} />
      <Posted />
      <Changed />
      <Twice />
      <Unknown url="/api/items" />
      <Middled />
      <OwnMiddled />
      <Configured />
      <ConfiguredGet />
      <ClosedByName />
    </ul>
  );
}
