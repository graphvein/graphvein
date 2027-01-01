// FN-I6: a file that only defines a table of TypeORM, which is read.
import { Column, Entity } from "typeorm";

@Entity()
export class Order {
  @Column()
  name: string;
}
