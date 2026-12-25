import { TypeOrmModuleOptions } from '@nestjs/typeorm';
import { User } from '../user/user.entity';
import { CreateUsers1773300000000 } from '../database/migrations/1773300000000-create-users';

export const databaseConfig = (): TypeOrmModuleOptions => ({
  type: 'postgres',
  host: process.env.DATABASE_HOST || 'localhost',
  port: parseInt(process.env.DATABASE_PORT || '5432', 10),
  username: process.env.DATABASE_USER || 'postgres',
  password: process.env.DATABASE_PASSWORD || 'postgres',
  database: process.env.DATABASE_NAME || 'users_db',
  entities: [User],
  migrations: [CreateUsers1773300000000],
  migrationsRun: true,
  synchronize: false,
  logging: process.env.DATABASE_LOGGING === 'true',
});
