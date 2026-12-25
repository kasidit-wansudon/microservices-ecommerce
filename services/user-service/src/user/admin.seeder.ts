import { Injectable, Logger, OnApplicationBootstrap } from '@nestjs/common';
import * as bcrypt from 'bcryptjs';
import { UserService } from './user.service';
import { UserRole } from './user.entity';

/**
 * Creates the first administrator from ADMIN_EMAIL and ADMIN_PASSWORD. Nobody
 * can register as one, so without it no product could ever be added.
 */
@Injectable()
export class AdminSeeder implements OnApplicationBootstrap {
  private readonly logger = new Logger(AdminSeeder.name);

  constructor(private readonly userService: UserService) {}

  async onApplicationBootstrap(): Promise<void> {
    const email = process.env.ADMIN_EMAIL?.trim().toLowerCase();
    const password = process.env.ADMIN_PASSWORD;
    if (!email || !password) {
      return;
    }
    if (await this.userService.findByEmail(email)) {
      return;
    }
    await this.userService.createUser(
      {
        email,
        password: await bcrypt.hash(password, 10),
        firstName: 'Shop',
        lastName: 'Admin',
      },
      UserRole.ADMIN,
    );
    this.logger.log('Administrator account created');
  }
}
